package app

import (
	"context"
	"errors"
	"log"
	"net/http"

	"github.com/stripe/stripe-go/v85"
)

// refundMetadataKey marks a refund at Stripe with the request of ours that made it.
const refundMetadataKey = "ticket_refund_id"

func (p *stripePaymentProvider) RefundCheckout(ctx context.Context, req refundRequest) error {
	payment, err := p.checkoutPayment(ctx, req.AccountID, req.SessionID)
	if err != nil {
		return stripeRefundError(req.AccountID, err)
	}
	params := &stripe.RefundCreateParams{
		PaymentIntent: stripe.String(payment),
		// Naming the whole amount makes Stripe refuse when part of it was refunded.
		Amount:   stripe.Int64(int64(req.AmountCents)),
		Metadata: map[string]string{refundMetadataKey: req.RefundID},
	}
	params.SetIdempotencyKey("ticket-refund-" + req.RefundID)
	onAccount(&params.Params, req.AccountID)
	if _, err := p.client.V1Refunds.Create(ctx, params); err != nil {
		return stripeRefundError(req.AccountID, err)
	}
	return nil
}

func (p *stripePaymentProvider) CheckoutRefunds(ctx context.Context, accountID, sessionID string) ([]paymentRefund, error) {
	payment, err := p.checkoutPayment(ctx, accountID, sessionID)
	if err != nil {
		return nil, stripeChargeError(accountID, err)
	}
	params := &stripe.RefundListParams{PaymentIntent: stripe.String(payment)}
	if accountID != "" {
		params.SetStripeAccount(accountID)
	}
	var refunds []paymentRefund
	for refund, err := range p.client.V1Refunds.List(ctx, params).All(ctx) {
		if err != nil {
			return nil, stripeChargeError(accountID, err)
		}
		refunds = append(refunds, refundFromStripe(refund))
	}
	return refunds, nil
}

// checkoutPayment returns the ID of the payment that a checkout took.
func (p *stripePaymentProvider) checkoutPayment(ctx context.Context, accountID, sessionID string) (string, error) {
	params := &stripe.CheckoutSessionRetrieveParams{}
	onAccount(&params.Params, accountID)
	session, err := p.client.V1CheckoutSessions.Retrieve(ctx, sessionID, params)
	if err != nil {
		return "", err
	}
	if session.PaymentIntent == nil || session.PaymentIntent.ID == "" {
		return "", errors.New("checkout has no payment")
	}
	return session.PaymentIntent.ID, nil
}

func refundFromStripe(refund *stripe.Refund) paymentRefund {
	result := paymentRefund{ID: refund.ID, RequestID: refund.Metadata[refundMetadataKey], AmountCents: refund.Amount}
	switch refund.Status {
	case stripe.RefundStatusSucceeded:
		result.Status = refundSucceeded
	case stripe.RefundStatusCanceled:
		result.Status, result.Reason = refundFailed, refundCancelled
	case stripe.RefundStatusFailed:
		result.Status, result.Reason = refundFailed, refundRefused
		switch refund.FailureReason {
		case stripe.RefundFailureReasonExpiredOrCanceledCard, stripe.RefundFailureReasonLostOrStolenCard:
			result.Reason = refundCardUnavailable
		case "insufficient_funds":
			result.Reason = refundLowBalance
		case "charge_for_pending_refund_disputed":
			result.Reason = refundDisputed
		}
	default:
		result.Status, result.Reason = refundHeld, refundProcessing
		if refund.PendingReason == stripe.RefundPendingReasonInsufficientFunds {
			result.Reason = refundLowBalance
		}
	}
	return result
}

// stripeRefundError tells a refund that Stripe refused from one that may have been
// made although no clear answer came back.
func stripeRefundError(accountID string, err error) error {
	if errors.Is(stripeChargeError(accountID, err), errAccountGone) {
		return refundRefusal(refundAccountGone)
	}
	var refused *stripe.Error
	if !errors.As(err, &refused) {
		return err
	}
	switch {
	case refused.Code == stripe.ErrorCodeChargeDisputed, refused.Code == stripe.ErrorCodeRefundDisputedPayment:
		return refundRefusal(refundDisputed)
	case refused.Code == stripe.ErrorCodeChargeAlreadyRefunded:
		return refundRefusal(refundAlreadyMade)
	case refused.HTTPStatusCode == http.StatusConflict, refused.HTTPStatusCode == http.StatusTooManyRequests,
		refused.HTTPStatusCode < http.StatusBadRequest, refused.HTTPStatusCode >= http.StatusInternalServerError:
		return err
	case refused.Param == "amount":
		return refundRefusal(refundPartlyMade)
	}
	log.Printf("stripe refused a refund: status=%d type=%s code=%s", refused.HTTPStatusCode, refused.Type, refused.Code)
	return refundRefusal(refundRefused)
}
