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

// paymentChange is what Stripe says about a payment after a refund or dispute.
type paymentChange struct {
	// checkoutID is empty when no checkout of ours took the payment.
	checkoutID string
	// dispute is nil when the notice is about a refund.
	dispute *stripe.Dispute
	refunds []paymentRefund
}

func isPaymentChange(event stripe.EventType) bool {
	switch event {
	case stripe.EventTypeChargeRefunded, stripe.EventTypeRefundUpdated, stripe.EventTypeRefundFailed, stripe.EventTypeChargeDisputeCreated:
		return true
	}
	return false
}

// readPaymentChange asks the provider which checkout took the payment that a notice
// is about, and what became of its refunds. charge.refunded also arrives for a
// refund that the provider has not paid out, so the notice alone does not say
// whether the guest has the money.
func (a *App) readPaymentChange(ctx context.Context, event stripe.Event) (paymentChange, error) {
	var change paymentChange
	var payment *stripe.PaymentIntent
	switch event.Type {
	case stripe.EventTypeChargeRefunded:
		var charge stripe.Charge
		if err := json.Unmarshal(event.Data.Raw, &charge); err != nil {
			return change, err
		}
		payment = charge.PaymentIntent
	case stripe.EventTypeRefundUpdated, stripe.EventTypeRefundFailed:
		var refund stripe.Refund
		if err := json.Unmarshal(event.Data.Raw, &refund); err != nil {
			return change, err
		}
		payment = refund.PaymentIntent
	case stripe.EventTypeChargeDisputeCreated:
		change.dispute = &stripe.Dispute{}
		if err := json.Unmarshal(event.Data.Raw, change.dispute); err != nil {
			return change, err
		}
		payment = change.dispute.PaymentIntent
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
	if err != nil || change.checkoutID == "" || change.dispute != nil {
		return change, err
	}
	change.refunds, err = a.payments.CheckoutRefunds(ctx, event.Account, change.checkoutID)
	return change, err
}

// applyPaymentChange records a refund or dispute against its ticket. Only a full
// refund before the event closes changes the ticket: it stops admitting anyone
// and frees its place. Everything else is shown to the people who handle money.
func (a *App) applyPaymentChange(ctx context.Context, tx pgx.Tx, webhookEventID string, change paymentChange) error {
	var ticket webhookTicketRow
	if change.checkoutID != "" {
		var err error
		if ticket, err = lockPaidTicket(ctx, tx, change.checkoutID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	if ticket.ID == "" {
		return a.setStripeWebhookOutcomeLink(ctx, tx, webhookEventID, "ignored", "unknown_payment", "", "")
	}
	if change.dispute != nil {
		return a.markPaymentProblem(ctx, tx, webhookEventID, "disputed", ticket.ID, "", ticket.EventID, &change.dispute.Amount, string(change.dispute.Currency))
	}
	switch ticket.PaymentStatus {
	case "paid", "refunded":
	case "pending":
		// The refund overtook the payment's own notice. Failing makes Stripe send
		// it again; by then the payment is recorded or the hold has been settled.
		return errPaymentNotRecorded
	default:
		return a.setStripeWebhookOutcomeLink(ctx, tx, webhookEventID, "ignored", "ticket_not_paid", ticket.ID, "")
	}
	result, err := recordRefunds(ctx, tx, ticket, change.refunds, webhookEventID)
	if err != nil {
		return err
	}
	switch result {
	case "refunded":
		return a.setStripeWebhookOutcomeLink(ctx, tx, webhookEventID, "refunded", "", ticket.ID, "")
	case "":
		return a.setStripeWebhookOutcomeLink(ctx, tx, webhookEventID, "ignored", "duplicate_refund", ticket.ID, "")
	case "refund_held":
		return a.setStripeWebhookOutcomeLink(ctx, tx, webhookEventID, "ignored", "refund_held", ticket.ID, "")
	default:
		paid := int64(ticket.AmountCents)
		return a.markPaymentProblem(ctx, tx, webhookEventID, result, ticket.ID, "", ticket.EventID, &paid, ticket.Currency)
	}
}
