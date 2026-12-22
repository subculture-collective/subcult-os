package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/stripe/stripe-go/v85"
)

// errPaymentNotRecorded refuses a refund of a payment this app has not yet
// recorded, so Stripe delivers the notice again later.
var errPaymentNotRecorded = errors.New("refund arrived before its payment was recorded")

// paymentChange is a refund or dispute that Stripe reports for a payment made
// outside this app's control, usually from the Stripe dashboard.
type paymentChange struct {
	// kind is "refunded", "partly_refunded" or "disputed".
	kind string
	// amountCents is what the guest paid, or the disputed amount.
	amountCents int64
	currency    string
	// checkoutID is empty when no checkout of ours took the payment.
	checkoutID string
}

// readPaymentChange reads a charge.refunded or charge.dispute.created notice and
// asks the provider which checkout took the payment.
func (a *App) readPaymentChange(ctx context.Context, event stripe.Event) (paymentChange, error) {
	var change paymentChange
	var payment *stripe.PaymentIntent
	switch event.Type {
	case stripe.EventTypeChargeRefunded:
		var charge stripe.Charge
		if err := json.Unmarshal(event.Data.Raw, &charge); err != nil {
			return change, err
		}
		change.kind = "partly_refunded"
		if charge.Refunded {
			change.kind = "refunded"
		}
		change.amountCents, change.currency, payment = charge.Amount, string(charge.Currency), charge.PaymentIntent
	case stripe.EventTypeChargeDisputeCreated:
		var dispute stripe.Dispute
		if err := json.Unmarshal(event.Data.Raw, &dispute); err != nil {
			return change, err
		}
		change.kind, change.amountCents, change.currency, payment = "disputed", dispute.Amount, string(dispute.Currency), dispute.PaymentIntent
	default:
		return change, fmt.Errorf("not a payment change: %s", event.Type)
	}
	if payment == nil || strings.TrimSpace(payment.ID) == "" {
		return change, nil
	}
	if a.payments == nil {
		return change, errors.New("payment provider unavailable")
	}
	checkoutID, err := a.payments.CheckoutForPayment(ctx, event.Account, payment.ID)
	change.checkoutID = strings.TrimSpace(checkoutID)
	return change, err
}

// applyPaymentChange records a refund or dispute against its ticket. Only a full
// refund before the event closes changes the ticket: it stops admitting anyone
// and frees its place. Everything else is shown to the people who handle money.
func (a *App) applyPaymentChange(ctx context.Context, tx pgx.Tx, webhookEventID string, change paymentChange) error {
	var ticket webhookTicketRow
	if change.checkoutID != "" {
		err := tx.QueryRow(ctx, `
			select t.id, t.event_id, t.payment_status, e.status
			from tickets t join events e on e.id = t.event_id
			where t.stripe_checkout_session_id = $1
			for update of t
		`, change.checkoutID).Scan(&ticket.ID, &ticket.EventID, &ticket.PaymentStatus, &ticket.EventStatus)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	if ticket.ID == "" {
		return a.setStripeWebhookOutcomeLink(ctx, tx, webhookEventID, "ignored", "unknown_payment", "", "")
	}
	problem := func(reason string) error {
		return a.markPaymentProblem(ctx, tx, webhookEventID, reason, ticket.ID, "", ticket.EventID, &change.amountCents, change.currency)
	}
	switch {
	case change.kind == "disputed":
		return problem("disputed")
	case change.kind == "partly_refunded":
		return problem("partly_refunded")
	case ticket.PaymentStatus == "pending":
		// The refund overtook the payment's own notice. Failing makes Stripe send
		// it again; by then the payment is recorded or the hold has been settled.
		return errPaymentNotRecorded
	case ticket.PaymentStatus == "refunded":
		return a.setStripeWebhookOutcomeLink(ctx, tx, webhookEventID, "ignored", "duplicate_refund", ticket.ID, "")
	case ticket.PaymentStatus != "paid":
		return a.setStripeWebhookOutcomeLink(ctx, tx, webhookEventID, "ignored", "ticket_not_paid", ticket.ID, "")
	case eventStatusIsClosed(ticket.EventStatus):
		return problem("refunded_after_close")
	}
	if _, err := tx.Exec(ctx, `update tickets set payment_status = 'refunded' where id = $1 and payment_status = 'paid'`, ticket.ID); err != nil {
		return err
	}
	if err := auditTx(ctx, tx, "", "ticket.payment_refunded", "ticket", ticket.ID, map[string]any{
		"eventId":                 ticket.EventID,
		"stripeEventId":           webhookEventID,
		"stripeCheckoutSessionId": change.checkoutID,
		"paymentStatus":           "refunded",
	}); err != nil {
		return err
	}
	return a.setStripeWebhookOutcomeLink(ctx, tx, webhookEventID, "refunded", "", ticket.ID, "")
}
