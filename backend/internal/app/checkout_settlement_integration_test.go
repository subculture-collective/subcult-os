package app

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/stripe/stripe-go/v85"
)

// settlingProvider plays a provider that remembers requests by idempotency key.
type settlingProvider struct {
	refundLedger
	outage, dropReply, tooLate, paid bool
	sessions                         map[string]checkoutSessionRequest
	t                                *testing.T
	ended                            int
	// accounts holds the organizers' accounts it may use, by ID.
	accounts map[string]paymentAccountStatus
	// metadata replaces what this app put on the checkouts.
	metadata map[string]string
}

func (p *settlingProvider) id(request checkoutSessionRequest) string {
	return "cs_" + request.CheckoutAttemptID
}

func (p *settlingProvider) CreateCheckoutSession(_ context.Context, request checkoutSessionRequest) (checkoutSessionResponse, error) {
	if p.outage {
		return checkoutSessionResponse{}, errors.New("outage")
	}
	if request.AccountID != "" && p.accounts[request.AccountID] == "" {
		return checkoutSessionResponse{}, errAccountGone
	}
	earlier, repeated := p.sessions[request.ProviderIdempotencyKey]
	if repeated && earlier != request {
		p.t.Errorf("repeated request differs:\n%+v\n%+v", earlier, request)
	}
	if !repeated {
		if p.tooLate {
			return checkoutSessionResponse{}, errCheckoutNeverCreated
		}
		p.sessions[request.ProviderIdempotencyKey] = request
	}
	if p.dropReply {
		return checkoutSessionResponse{}, errors.New("reply lost")
	}
	return checkoutSessionResponse{ID: p.id(request), URL: "https://checkout.example/" + request.CheckoutAttemptID}, nil
}

func (p *settlingProvider) AccountStatus(_ context.Context, accountID string) (paymentAccountStatus, error) {
	if p.accounts[accountID] == "" {
		return "", errAccountGone
	}
	return p.accounts[accountID], nil
}

// CheckoutForPayment knows the payment of each checkout as "pi_" and its attempt.
func (p *settlingProvider) CheckoutForPayment(_ context.Context, accountID, paymentID string) (string, error) {
	for _, request := range p.sessions {
		if "pi_"+request.CheckoutAttemptID == paymentID && request.AccountID == accountID {
			return p.id(request), nil
		}
	}
	return "", nil
}

func (p *settlingProvider) EndCheckoutSession(_ context.Context, accountID, sessionID string) (checkoutOutcome, error) {
	if p.outage {
		return checkoutOutcome{}, errors.New("outage")
	}
	if accountID != "" && p.accounts[accountID] == "" {
		return checkoutOutcome{}, errAccountGone
	}
	p.ended++
	for _, request := range p.sessions {
		if p.id(request) == sessionID && request.AccountID == accountID {
			status := stripe.CheckoutSessionPaymentStatusUnpaid
			if p.paid {
				status = stripe.CheckoutSessionPaymentStatusPaid
			}
			metadata := map[string]string{"ticket_id": request.TicketID, "event_id": request.EventID, "checkout_attempt_id": request.CheckoutAttemptID}
			if p.metadata != nil {
				metadata = p.metadata
			}
			return checkoutOutcome{Paid: p.paid, Session: stripe.CheckoutSession{ID: sessionID, PaymentStatus: status, AmountTotal: int64(request.AmountCents), Currency: stripe.Currency(request.Currency), Metadata: metadata}}, nil
		}
	}
	return checkoutOutcome{}, errors.New("no such checkout")
}

type settlementFixture struct {
	lifecycleFixture
	t        *testing.T
	provider *settlingProvider
	eventID  string
	slug     string
}

func newSettlementFixture(t *testing.T) settlementFixture {
	fx := newLifecycleFixture(t)
	event := createEventWithPricing(t, fx, "Holds", 1, "fixed", 1500, "usd")
	eventID := mustString(t, event, "id")
	published := mustObject(t, postJSON(t, fx.app, fx.ownerCookie, "/api/events/"+eventID+"/publish", nil, http.StatusOK).JSON)
	provider := &settlingProvider{t: t, sessions: map[string]checkoutSessionRequest{}}
	fx.app.payments = provider
	return settlementFixture{fx, t, provider, eventID, mustString(t, published, "publicSlug")}
}

func (s settlementFixture) buy(want int) {
	s.t.Helper()
	postJSON(s.t, s.app, nil, "/api/public/events/"+s.slug+"/paid-reservations", map[string]any{"email": s.email("guest")}, want)
}

// later makes the attempts look old, and their hold over when ended is set.
func (s settlementFixture) later(ended bool) {
	s.t.Helper()
	// The stored request is left as sent: only the clock moves.
	if _, err := s.app.db.Exec(s.t.Context(), `
		update payment_checkout_attempts set updated_at = now() - interval '10 minutes',
		  hold_expires_at = case when $2 then now() - interval '1 second' else hold_expires_at end
		where ticket_id in (select id from tickets where event_id = $1)
	`, s.eventID, ended); err != nil {
		s.t.Fatal(err)
	}
	if err := s.app.settleDueCheckouts(s.t.Context()); err != nil {
		s.t.Fatal(err)
	}
}

func (s settlementFixture) expect(ticket, attempt string) {
	s.t.Helper()
	var gotTicket, gotAttempt string
	var request *string
	if err := s.app.db.QueryRow(s.t.Context(), `
		select t.payment_status, a.status, a.provider_request::text from tickets t join payment_checkout_attempts a on a.ticket_id = t.id
		where t.event_id = $1 order by a.created_at limit 1
	`, s.eventID).Scan(&gotTicket, &gotAttempt, &request); err != nil {
		s.t.Fatal(err)
	}
	if gotTicket != ticket || gotAttempt != attempt {
		s.t.Fatalf("ticket is %s and attempt %s, want %s and %s", gotTicket, gotAttempt, ticket, attempt)
	}
	if ended := attempt == "expired" || attempt == "fulfilled"; ended != (request == nil) {
		s.t.Fatalf("stored request kept=%v for a %s attempt", request != nil, attempt)
	}
}

func (s settlementFixture) problems() []any {
	s.t.Helper()
	return getJSON(s.t, s.app, s.ownerCookie, "/api/events/"+s.eventID+"/payment-problems", http.StatusOK).JSON.([]any)
}

func TestCheckoutHoldEndsAfterProviderOutage(t *testing.T) {
	s := newSettlementFixture(t)
	s.provider.outage = true
	s.buy(http.StatusBadGateway)
	s.buy(http.StatusConflict) // The event looks full.
	s.later(true)
	s.expect("pending", "unknown") // Without an answer the ticket stays held.

	s.provider.outage, s.provider.tooLate = false, true
	s.later(true)
	s.expect("cancelled", "expired")

	s.provider.tooLate = false
	s.buy(http.StatusOK) // The place is free again.
}

func TestUnclearCheckoutIsFoundAndCanStillBePaid(t *testing.T) {
	s := newSettlementFixture(t)
	s.provider.dropReply = true
	s.buy(http.StatusBadGateway)
	s.provider.dropReply = false
	s.later(false)
	s.expect("pending", "ready")
	if s.provider.ended != 0 {
		t.Fatal("ended a checkout before its hold was over")
	}
	s.provider.paid = true
	s.later(true)
	s.expect("paid", "fulfilled")
	if len(s.provider.sessions) != 1 || len(s.problems()) != 0 {
		t.Fatalf("sessions=%d problems=%v", len(s.provider.sessions), s.problems())
	}
}

func TestUnpaidCheckoutFreesItsPlaceAndLatePaymentIsShown(t *testing.T) {
	s := newSettlementFixture(t)
	s.buy(http.StatusOK)
	s.later(false)
	s.expect("pending", "ready")
	s.later(true)
	s.expect("cancelled", "expired")
	for _, request := range s.provider.sessions {
		event := checkoutAttemptEvent(t, testStripeEventID(t, "evt_late"), s.provider.id(request), request.TicketID, request.EventID, request.CheckoutAttemptID)
		if err := s.app.processStripeWebhookEvent(t.Context(), event); err != nil {
			t.Fatal(err)
		}
	}
	s.expect("cancelled", "expired")
	problems := s.problems()
	if len(problems) != 1 || mustObject(t, problems[0])["reason"] != "paid_after_release" || mustObject(t, problems[0])["amountReceivedCents"] != float64(1500) {
		t.Fatalf("problems=%v", problems)
	}
}

func TestLatePaymentForAReleasedUnknownCheckoutIsShown(t *testing.T) {
	s := newSettlementFixture(t)
	s.provider.dropReply = true
	s.buy(http.StatusBadGateway)
	var request checkoutSessionRequest
	for _, request = range s.provider.sessions {
	}
	// The provider has forgotten the request by the time it is settled.
	s.provider.sessions, s.provider.tooLate = map[string]checkoutSessionRequest{}, true
	s.later(true)
	s.expect("cancelled", "expired")
	if err := s.app.processStripeWebhookEvent(t.Context(), checkoutAttemptEvent(t, testStripeEventID(t, "evt_forgotten"), s.provider.id(request), request.TicketID, request.EventID, request.CheckoutAttemptID)); err != nil {
		t.Fatal(err)
	}
	s.expect("cancelled", "expired")
	if problems := s.problems(); len(problems) != 1 {
		t.Fatalf("problems=%v", problems)
	}
}

func TestSettledPaymentProblemIsNotRepeated(t *testing.T) {
	s := newSettlementFixture(t)
	s.buy(http.StatusOK)
	if _, err := s.app.db.Exec(t.Context(), `update tickets set amount_cents = 9 where event_id = $1`, s.eventID); err != nil {
		t.Fatal(err)
	}
	s.provider.paid = true
	s.later(true)
	s.later(true)
	s.expect("pending", "ready") // Money was received, so a person decides.
	if s.provider.ended != 1 || len(s.problems()) != 1 {
		t.Fatalf("ended=%d problems=%v", s.provider.ended, s.problems())
	}
	// Nobody is paying any more, so the show can close.
	report := postJSON(t, s.app, s.ownerCookie, "/api/events/"+s.eventID+"/end-of-night", map[string]any{}, http.StatusOK)
	if summary := mustObject(t, mustObject(t, report.JSON)["settlementSummary"]); summary["pendingTicketCount"] != float64(1) {
		t.Fatalf("summary = %v", summary)
	}
}

// The settlement can hear of a payment first, and Stripe's own notice can come much later.
func TestLateNoticeAboutAPaidTicketIsNoProblem(t *testing.T) {
	s := newSettlementFixture(t)
	s.buy(http.StatusOK)
	s.provider.paid = true
	s.later(true)
	s.expect("paid", "fulfilled")
	postJSON(t, s.app, s.ownerCookie, "/api/events/"+s.eventID+"/end-of-night", map[string]any{}, http.StatusOK)
	for _, request := range s.provider.sessions {
		notice := checkoutAttemptEvent(t, testStripeEventID(t, "evt_late"), s.provider.id(request), request.TicketID, request.EventID, request.CheckoutAttemptID)
		if err := s.app.processStripeWebhookEvent(t.Context(), notice); err != nil {
			t.Fatal(err)
		}
	}
	if problems := s.problems(); len(problems) != 0 {
		t.Fatalf("a guest with a paid ticket is listed as a problem: %v", problems)
	}
}

func TestOpenCheckoutDelaysClosingOnlyUntilItEnds(t *testing.T) {
	s := newSettlementFixture(t)
	s.buy(http.StatusOK)
	closing := "/api/events/" + s.eventID + "/end-of-night"
	if reply := postJSON(t, s.app, s.ownerCookie, closing, map[string]any{}, http.StatusConflict); !strings.Contains(reply.Body, "still paying") {
		t.Fatal(reply.Body)
	}
	// The hold is over now instead of in 45 minutes, so the next settlement ends it.
	s.later(false)
	s.expect("cancelled", "expired")
	postJSON(t, s.app, s.ownerCookie, closing, map[string]any{}, http.StatusOK)
}
