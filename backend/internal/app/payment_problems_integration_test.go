package app

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stripe/stripe-go/v85"
)

func paymentProblems(t *testing.T, fx lifecycleFixture, eventID string) ([]paymentProblemDTO, string) {
	t.Helper()
	reply := getJSON(t, fx.app, fx.ownerCookie, "/api/events/"+eventID+"/payment-problems", http.StatusOK)
	var problems []paymentProblemDTO
	if err := json.Unmarshal([]byte(reply.Body), &problems); err != nil {
		t.Fatal(err)
	}
	return problems, reply.Body
}

func TestPaymentAfterCloseAppearsForPeopleWhoHandleMoney(t *testing.T) {
	fx := newLifecycleFixture(t)
	eventID := mustString(t, createEventWithPricing(t, fx, "Night Market", 5, "fixed", 1500, "usd"), "id")
	otherEventID := mustString(t, createEventWithPricing(t, fx, "Other Night", 5, "fixed", 1500, "usd"), "id")
	fx.app.payments = failingCheckoutProvider{}
	slug := mustString(t, publishEvent(t, fx, eventID), "publicSlug")
	guest := fx.email("late")
	postJSON(t, fx.app, nil, "/api/public/events/"+slug+"/paid-reservations", map[string]any{"email": guest, "displayName": "Late Guest"}, http.StatusBadGateway)
	var ticketID, attemptID, code string
	if err := fx.app.db.QueryRow(t.Context(), `select t.id, a.id, t.code from tickets t join payment_checkout_attempts a on a.ticket_id = t.id where t.event_id = $1`, eventID).Scan(&ticketID, &attemptID, &code); err != nil {
		t.Fatal(err)
	}
	if problems, body := paymentProblems(t, fx, eventID); len(problems) != 0 || strings.TrimSpace(body) != "[]" {
		t.Fatalf("problems before any payment = %s", body)
	}
	sessionID, webhookID := testStripeSessionID(t, "cs_late"), testStripeEventID(t, "evt_late")
	// An event cannot close while a payment is pending, so the checkout expires first.
	if err := fx.app.processStripeWebhookEvent(t.Context(), checkoutAttemptEventType(t, stripe.EventTypeCheckoutSessionExpired, testStripeEventID(t, "evt_expired"), sessionID, ticketID, eventID, attemptID, 1500, "usd")); err != nil {
		t.Fatal(err)
	}
	postJSON(t, fx.app, fx.ownerCookie, "/api/events/"+eventID+"/end-of-night", map[string]any{}, http.StatusOK)

	late := checkoutAttemptEvent(t, webhookID, sessionID, ticketID, eventID, attemptID)
	for range 2 { // Stripe can deliver the same event twice.
		if err := fx.app.processStripeWebhookEvent(t.Context(), late); err != nil {
			t.Fatal(err)
		}
	}

	problems, body := paymentProblems(t, fx, eventID)
	if len(problems) != 1 {
		t.Fatalf("problems = %s", body)
	}
	got := problems[0]
	if got.ID != webhookID || got.Reason != "event_closed" || got.AmountReceivedCents == nil || *got.AmountReceivedCents != 1500 || got.Currency == nil || *got.Currency != "usd" {
		t.Fatalf("problem = %s", body)
	}
	if got.Ticket == nil || got.Ticket.ID != ticketID || got.Ticket.DisplayName == nil || *got.Ticket.DisplayName != "Late Guest" || got.Ticket.PaymentStatus != "cancelled" {
		t.Fatalf("problem ticket = %s", body)
	}
	for _, private := range []string{guest, code, sessionID, attemptID, "metadata"} {
		if strings.Contains(body, private) {
			t.Errorf("list exposes %q: %s", private, body)
		}
	}
	if problems, body := paymentProblems(t, fx, otherEventID); len(problems) != 0 {
		t.Fatalf("another event shows the problem: %s", body)
	}

	_, memberID := memberIdentity(t, fx)
	path := "/api/events/" + eventID + "/payment-problems"
	for role, want := range map[string]int{
		roleFinance: http.StatusOK, roleOrganizer: http.StatusForbidden, roleDoor: http.StatusForbidden,
		roleCrew: http.StatusForbidden, roleMember: http.StatusForbidden, roleParticipant: http.StatusForbidden,
	} {
		if _, err := fx.app.db.Exec(t.Context(), `update workspace_members set role = $2 where id = $1`, memberID, role); err != nil {
			t.Fatal(err)
		}
		getJSON(t, fx.app, fx.memberCookie, path, want)
	}
	getJSON(t, fx.app, nil, path, http.StatusUnauthorized)
}

func TestPaymentProblemsKeepWhatIsKnown(t *testing.T) {
	fx := newLifecycleFixture(t)
	eventID := mustString(t, createEventWithPricing(t, fx, "Night Market", 5, "fixed", 1500, "usd"), "id")
	completed, expired := stripe.EventTypeCheckoutSessionCompleted, stripe.EventTypeCheckoutSessionExpired
	unknown := uuid.NewString()

	// ticket and attempt say what the callback names: the real one, or a stand-in.
	for name, tc := range map[string]struct {
		kind            stripe.EventType
		ticket, attempt string
		status          string
		amount          int64
		currency        string
		reason          string
		hasTicket       bool
		received        bool
	}{
		"wrong amount":            {completed, "real", "", "paid", 1499, "usd", "amount_mismatch", true, true},
		"wrong currency":          {completed, "real", "", "paid", 1500, "eur", "currency_mismatch", true, true},
		"unknown attempt":         {completed, "real", unknown, "paid", 1500, "usd", "unknown_attempt", true, true},
		"unreadable attempt":      {completed, "real", "nonsense", "paid", 1500, "usd", "invalid_attempt", true, true},
		"unknown ticket":          {completed, unknown, "", "paid", 1500, "usd", "unknown_ticket", false, true},
		"unreadable ticket":       {completed, "nonsense", "", "paid", 1500, "usd", "invalid_ticket", false, true},
		"no ticket":               {completed, "", "", "paid", 1500, "usd", "missing_ticket_or_session", false, true},
		"not paid":                {completed, "real", "", "unpaid", 1500, "usd", "payment_not_paid", true, false},
		"expired, unknown ticket": {expired, unknown, "", "unpaid", 1500, "usd", "unknown_ticket", false, false},
	} {
		t.Run(name, func(t *testing.T) {
			ticketID, sessionID := insertPendingStripeTicket(t, fx, eventID, fx.email("guest"), "Guest", testStripeSessionID(t, "cs"))
			named := tc.ticket
			if named == "real" {
				named = ticketID
			}
			raw, err := json.Marshal(map[string]any{"id": sessionID, "object": "checkout.session", "payment_status": tc.status, "amount_total": tc.amount, "currency": tc.currency,
				"metadata": map[string]string{"ticket_id": named, "event_id": eventID, "checkout_attempt_id": tc.attempt}})
			if err != nil {
				t.Fatal(err)
			}
			webhookID := testStripeEventID(t, "evt")
			if err := fx.app.processStripeWebhookEvent(t.Context(), stripe.Event{ID: webhookID, Type: tc.kind, Data: &stripe.EventData{Raw: raw}}); err != nil {
				t.Fatal(err)
			}
			problems, body := paymentProblems(t, fx, eventID)
			for _, got := range problems {
				if got.ID != webhookID {
					continue
				}
				if got.Reason != tc.reason || (got.Ticket != nil) != tc.hasTicket || (got.Ticket != nil && got.Ticket.ID != ticketID) {
					t.Fatalf("problem = %+v", got)
				}
				if (got.AmountReceivedCents != nil) != tc.received || (got.Currency != nil) != tc.received ||
					(tc.received && (*got.AmountReceivedCents != tc.amount || *got.Currency != tc.currency)) {
					t.Fatalf("problem amount = %+v", got)
				}
				return
			}
			t.Fatalf("%s is not in %s", webhookID, body)
		})
	}
}

func TestPaymentProblemForAnUnknownEventIsKept(t *testing.T) {
	fx := newLifecycleFixture(t)
	webhookID := testStripeEventID(t, "evt_nowhere")
	if err := fx.app.processStripeWebhookEvent(t.Context(), checkoutAttemptEvent(t, webhookID, testStripeSessionID(t, "cs_nowhere"), uuid.NewString(), uuid.NewString(), "")); err != nil {
		t.Fatal(err)
	}
	var outcome string
	var hasEvent bool
	if err := fx.app.db.QueryRow(t.Context(), `select outcome, event_id is not null from payment_webhook_events where id = $1`, webhookID).Scan(&outcome, &hasEvent); err != nil {
		t.Fatal(err)
	}
	if outcome != "anomalous" || hasEvent {
		t.Fatalf("outcome = %s, has event = %v", outcome, hasEvent)
	}
}
