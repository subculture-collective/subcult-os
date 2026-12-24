package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stripe/stripe-go/v85"
)

// refundingProvider knows which checkout took each payment, as Stripe would.
type refundingProvider struct {
	refundLedger
	checkouts map[string]string
	outage    bool
}

func (p *refundingProvider) CheckoutForPayment(_ context.Context, _, paymentID string) (string, error) {
	if p.outage {
		return "", errors.New("outage")
	}
	return p.checkouts[paymentID], nil
}

type refundFixture struct {
	lifecycleFixture
	t         *testing.T
	eventID   string
	slug      string
	ticketID  string
	code      string
	paymentID string
	sessionID string
	provider  *refundingProvider
}

// newRefundFixture sells the event's only ticket through Stripe.
func newRefundFixture(t *testing.T) refundFixture {
	fx := newLifecycleFixture(t)
	eventID := mustString(t, createEventWithPricing(t, fx, "Night Market", 1, "fixed", 1500, "usd"), "id")
	slug := mustString(t, publishEvent(t, fx, eventID), "publicSlug")
	ticketID, sessionID := insertPendingStripeTicket(t, fx, eventID, fx.email("buyer"), "Refund Guest", testStripeSessionID(t, "cs_refund"))
	var code string
	if err := fx.app.db.QueryRow(t.Context(), `update tickets set payment_status = 'paid', paid_at = now() where id = $1 returning code`, ticketID).Scan(&code); err != nil {
		t.Fatal(err)
	}
	paymentID := testStripeID(t, "pi_refund")
	provider := &refundingProvider{checkouts: map[string]string{paymentID: sessionID}}
	fx.app.payments = provider
	grantFixtureDoorPermission(t, fx)
	return refundFixture{fx, t, eventID, slug, ticketID, code, paymentID, sessionID, provider}
}

// inStripe makes a refund in Stripe's Dashboard.
func (r refundFixture) inStripe(amountCents int64) {
	r.provider.add(r.sessionID, paymentRefund{ID: testStripeID(r.t, "re_dashboard"), Status: refundSucceeded, AmountCents: amountCents})
}

// notice builds an event about the payment. A refund's says no more than Stripe does:
// charge.refunded reads the same whether the money has moved or not.
func (r refundFixture) notice(kind stripe.EventType, paymentID string) stripe.Event {
	r.t.Helper()
	object := map[string]any{"id": testStripeID(r.t, "ch_refund"), "object": "charge", "amount": 1500, "currency": "usd", "refunded": true, "amount_refunded": 1500}
	switch kind {
	case stripe.EventTypeRefundUpdated, stripe.EventTypeRefundFailed:
		object = map[string]any{"id": testStripeID(r.t, "re_refund"), "object": "refund", "amount": 1500, "currency": "usd"}
	case stripe.EventTypeChargeDisputeCreated:
		object = map[string]any{"id": testStripeID(r.t, "dp_refund"), "object": "dispute", "amount": 1500, "currency": "usd", "status": "needs_response"}
	}
	if paymentID != "" {
		object["payment_intent"] = paymentID
	}
	raw, err := json.Marshal(object)
	if err != nil {
		r.t.Fatal(err)
	}
	return stripe.Event{ID: testStripeEventID(r.t, "evt_"+uuid.NewString()), Type: kind, Data: &stripe.EventData{Raw: raw}}
}

func (r refundFixture) send(event stripe.Event) {
	r.t.Helper()
	if err := r.app.processStripeWebhookEvent(r.t.Context(), event); err != nil {
		r.t.Fatal(err)
	}
}

func (r refundFixture) paymentStatus() string {
	r.t.Helper()
	var status string
	if err := r.app.db.QueryRow(r.t.Context(), `select payment_status from tickets where id = $1`, r.ticketID).Scan(&status); err != nil {
		r.t.Fatal(err)
	}
	return status
}

func (r refundFixture) outcome(event stripe.Event) (string, string) {
	r.t.Helper()
	var outcome string
	var reason *string
	if err := r.app.db.QueryRow(r.t.Context(), `select outcome, outcome_reason from payment_webhook_events where id = $1`, event.ID).Scan(&outcome, &reason); err != nil {
		r.t.Fatal(err)
	}
	if reason == nil {
		return outcome, ""
	}
	return outcome, *reason
}

func (r refundFixture) remaining() int {
	r.t.Helper()
	public := getJSON(r.t, r.app, nil, "/api/public/events/"+r.slug, http.StatusOK).JSON.(map[string]any)
	return int(public["remainingTickets"].(float64))
}

func (r refundFixture) doorFinds() int {
	r.t.Helper()
	return len(getJSON(r.t, r.app, r.memberCookie, "/api/events/"+r.eventID+"/door/tickets?query=refund", http.StatusOK).JSON.([]any))
}

func TestFullRefundInStripeStopsTheTicketAndFreesItsPlace(t *testing.T) {
	r := newRefundFixture(t)
	if r.remaining() != 0 || r.doorFinds() != 1 {
		t.Fatalf("before the refund: remaining=%d door=%d", r.remaining(), r.doorFinds())
	}

	r.inStripe(1500)
	refund := r.notice(stripe.EventTypeChargeRefunded, r.paymentID)
	for range 2 { // Stripe can deliver the same notice twice.
		r.send(refund)
	}
	if got := r.paymentStatus(); got != "refunded" {
		t.Fatalf("ticket payment status = %s", got)
	}
	if outcome, reason := r.outcome(refund); outcome != "refunded" || reason != "" {
		t.Fatalf("outcome = %s %s", outcome, reason)
	}
	if r.remaining() != 1 || r.doorFinds() != 0 {
		t.Fatalf("after the refund: remaining=%d door=%d", r.remaining(), r.doorFinds())
	}
	postJSON(t, r.app, r.memberCookie, "/api/events/"+r.eventID+"/door/check-ins", map[string]any{"code": r.code}, http.StatusConflict)

	var audits int
	if err := r.app.db.QueryRow(t.Context(), `select count(*) from audit_entries where action = 'ticket.payment_refunded' and subject_id = $1`, r.ticketID).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if audits != 1 {
		t.Fatalf("refund audit entries = %d", audits)
	}

	// A second notice for the same refund changes nothing.
	again := r.notice(stripe.EventTypeChargeRefunded, r.paymentID)
	r.send(again)
	if outcome, reason := r.outcome(again); outcome != "ignored" || reason != "duplicate_refund" {
		t.Fatalf("second notice outcome = %s %s", outcome, reason)
	}
	if problems, body := paymentProblems(t, r.lifecycleFixture, r.eventID); len(problems) != 0 {
		t.Fatalf("a refund made before close is not a problem: %s", body)
	}

	report := mustObject(t, postJSON(t, r.app, r.ownerCookie, "/api/events/"+r.eventID+"/end-of-night", map[string]any{}, http.StatusOK).JSON)
	summary := mustObject(t, report["settlementSummary"])
	if summary["grossPaidRevenueCents"].(float64) != 0 || summary["paidTicketCount"].(float64) != 0 || report["ticketsReserved"].(float64) != 0 {
		t.Fatalf("settlement counts the refunded ticket: %#v", report)
	}
}

func TestRefundBeforeThePaymentIsRecordedIsSentAgain(t *testing.T) {
	r := newRefundFixture(t)
	if _, err := r.app.db.Exec(t.Context(), `update tickets set payment_status = 'pending', paid_at = null where id = $1`, r.ticketID); err != nil {
		t.Fatal(err)
	}
	r.inStripe(1500)
	refund := r.notice(stripe.EventTypeChargeRefunded, r.paymentID)
	if err := r.app.processStripeWebhookEvent(t.Context(), refund); !errors.Is(err, errPaymentNotRecorded) {
		t.Fatalf("err = %v", err)
	}
	assertWebhookEventCount(t, r.lifecycleFixture, refund.ID, 0)

	if _, err := r.app.db.Exec(t.Context(), `update tickets set payment_status = 'paid', paid_at = now() where id = $1`, r.ticketID); err != nil {
		t.Fatal(err)
	}
	r.send(refund)
	if got := r.paymentStatus(); got != "refunded" {
		t.Fatalf("ticket payment status after the payment was recorded = %s", got)
	}
}

func TestPartialRefundAndDisputeAreShownWithoutChangingTheTicket(t *testing.T) {
	r := newRefundFixture(t)
	r.inStripe(500)
	partial := r.notice(stripe.EventTypeChargeRefunded, r.paymentID)
	dispute := r.notice(stripe.EventTypeChargeDisputeCreated, r.paymentID)
	r.send(partial)
	r.send(r.notice(stripe.EventTypeRefundUpdated, r.paymentID)) // Says nothing new.
	r.send(dispute)

	if got := r.paymentStatus(); got != "paid" {
		t.Fatalf("ticket payment status = %s", got)
	}
	if r.remaining() != 0 || r.doorFinds() != 1 {
		t.Fatalf("remaining=%d door=%d", r.remaining(), r.doorFinds())
	}
	problems, body := paymentProblems(t, r.lifecycleFixture, r.eventID)
	if len(problems) != 2 {
		t.Fatalf("problems = %s", body)
	}
	reasons := map[string]string{}
	for _, problem := range problems {
		if problem.Ticket == nil || problem.Ticket.ID != r.ticketID || problem.Ticket.PaymentStatus != "paid" || problem.AmountReceivedCents == nil || *problem.AmountReceivedCents != 1500 {
			t.Fatalf("problem = %s", body)
		}
		reasons[problem.ID] = problem.Reason
	}
	if reasons[partial.ID] != "partly_refunded" || reasons[dispute.ID] != "disputed" {
		t.Fatalf("reasons = %v", reasons)
	}
}

func TestRefundAfterCloseIsShownAndTheTicketKeepsItsRecord(t *testing.T) {
	r := newRefundFixture(t)
	postJSON(t, r.app, r.ownerCookie, "/api/events/"+r.eventID+"/end-of-night", map[string]any{}, http.StatusOK)

	r.inStripe(1500)
	refund := r.notice(stripe.EventTypeChargeRefunded, r.paymentID)
	r.send(refund)
	if got := r.paymentStatus(); got != "paid" {
		t.Fatalf("ticket payment status after close = %s", got)
	}
	problems, body := paymentProblems(t, r.lifecycleFixture, r.eventID)
	if len(problems) != 1 || problems[0].ID != refund.ID || problems[0].Reason != "refunded_after_close" {
		t.Fatalf("problems = %s", body)
	}
}

func TestRefundOfAPaymentFromElsewhereIsIgnored(t *testing.T) {
	r := newRefundFixture(t)
	for _, paymentID := range []string{testStripeID(t, "pi_elsewhere"), ""} {
		refund := r.notice(stripe.EventTypeChargeRefunded, paymentID)
		r.send(refund)
		if outcome, reason := r.outcome(refund); outcome != "ignored" || reason != "unknown_payment" {
			t.Fatalf("payment %q outcome = %s %s", paymentID, outcome, reason)
		}
	}
	if got := r.paymentStatus(); got != "paid" {
		t.Fatalf("ticket payment status = %s", got)
	}
}

func TestRefundNoticeIsRetriedWhenStripeCannotBeAsked(t *testing.T) {
	r := newRefundFixture(t)
	r.provider.outage = true
	r.inStripe(1500)
	refund := r.notice(stripe.EventTypeChargeRefunded, r.paymentID)
	if err := r.app.processStripeWebhookEvent(t.Context(), refund); err == nil {
		t.Fatal("notice accepted while Stripe could not be asked")
	}
	assertWebhookEventCount(t, r.lifecycleFixture, refund.ID, 0)

	r.provider.outage = false
	r.send(refund)
	if got := r.paymentStatus(); got != "refunded" {
		t.Fatalf("ticket payment status after retry = %s", got)
	}
}

func TestLateNoticeAboutARefundedTicketIsNoProblem(t *testing.T) {
	r := newRefundFixture(t)
	r.inStripe(1500)
	r.send(r.notice(stripe.EventTypeChargeRefunded, r.paymentID))
	event := checkoutAttemptEvent(t, testStripeEventID(t, "evt_late"), r.sessionID, r.ticketID, r.eventID, "")
	r.send(event)
	if outcome, reason := r.outcome(event); outcome != "ignored" || reason != "duplicate_completed" {
		t.Fatalf("outcome=%s reason=%s", outcome, reason)
	}
}
