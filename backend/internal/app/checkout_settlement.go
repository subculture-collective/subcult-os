package app

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stripe/stripe-go/v85"
)

const (
	// Stripe accepts a checkout end time at least 30 minutes ahead. The rest is
	// time to repeat a request whose outcome is unclear while that still holds.
	checkoutHoldLifetime = 45 * time.Minute
	// How long an attempt is left alone after it was created or last tried.
	checkoutSettleRetry  = 5 * time.Minute
	checkoutSettleBatch  = 20
	checkoutSettleEvery  = time.Minute
	checkoutProviderWait = 30 * time.Second
)

// errCheckoutNeverCreated means the provider holds no checkout for the request
// and will not create one now.
var errCheckoutNeverCreated = errors.New("checkout was never created")

// checkoutOutcome is a checkout that can no longer be paid.
type checkoutOutcome struct {
	Session stripe.CheckoutSession
	// Paid is false when it ended without a payment.
	Paid bool
}

type dueCheckout struct {
	AttemptID, TicketID, EventID, SessionID, AccountID string
	Request                                            *checkoutSessionRequest
	HoldEnded                                          bool
}

// RunCheckoutSettlement settles checkouts until ctx ends. Without a payment
// provider there are none, and it returns at once.
func (a *App) RunCheckoutSettlement(ctx context.Context) {
	if a.payments == nil || a.db == nil {
		return
	}
	for {
		if err := a.settleDueCheckouts(ctx); err != nil && ctx.Err() == nil {
			log.Print("checkout settlement failed; retrying in a minute")
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(checkoutSettleEvery):
		}
	}
}

// settleDueCheckouts finds out what happened to unclear attempts and ends the
// checkouts whose hold is over. A ticket gives up its place only once the
// provider says that its checkout can no longer be paid. While the provider does
// not answer, the ticket stays held and is tried again later.
func (a *App) settleDueCheckouts(ctx context.Context) error {
	for range checkoutSettleBatch {
		due, err := a.claimDueCheckout(ctx)
		if err != nil {
			return err
		}
		if due == nil {
			return nil
		}
		if err := a.settleCheckout(ctx, *due); err != nil {
			// The provider's error text may contain request details.
			log.Printf("checkout attempt %s is not settled yet", due.AttemptID)
		}
	}
	return nil
}

// claimDueCheckout moves updated_at, so an attempt that cannot be settled waits
// its turn behind the others.
func (a *App) claimDueCheckout(ctx context.Context) (*dueCheckout, error) {
	var due dueCheckout
	var request []byte
	err := a.db.QueryRow(ctx, `
		update payment_checkout_attempts set updated_at = now()
		where id = (
			select a.id
			from payment_checkout_attempts a
			join tickets t on t.id = a.ticket_id
			where t.payment_status = 'pending'
			  and a.status in ('creating', 'unknown', 'ready')
			  and a.updated_at <= now() - make_interval(secs => $1)
			  and ((a.provider_session_id is null and a.provider_request is not null)
			       or (a.provider_session_id is not null and a.hold_expires_at <= now()))
			  -- Already settled, but with a payment problem that a person must decide.
			  and not exists (select 1 from payment_webhook_events e where e.id = a.provider_session_id)
			order by a.updated_at, a.id
			for update of a skip locked
			limit 1
		)
		returning id, ticket_id, (select event_id from tickets where id = ticket_id), coalesce(provider_session_id, ''), coalesce(provider_account_id, ''), provider_request, hold_expires_at <= now()
	`, checkoutSettleRetry.Seconds()).Scan(&due.AttemptID, &due.TicketID, &due.EventID, &due.SessionID, &due.AccountID, &request, &due.HoldEnded)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if request != nil {
		due.Request = &checkoutSessionRequest{}
		if err := json.Unmarshal(request, due.Request); err != nil {
			return nil, err
		}
	}
	return &due, nil
}

func (a *App) settleCheckout(ctx context.Context, due dueCheckout) error {
	if due.SessionID == "" {
		callCtx, cancel := context.WithTimeout(ctx, checkoutProviderWait)
		checkout, err := a.payments.CreateCheckoutSession(callCtx, *due.Request)
		cancel()
		// Nobody was sent to a checkout that this app has no answer for, so with the
		// account gone it cannot have been paid.
		if errors.Is(err, errCheckoutNeverCreated) || errors.Is(err, errAccountGone) {
			return a.releaseUncreatedCheckout(ctx, due)
		}
		if err != nil {
			return err
		}
		if strings.TrimSpace(checkout.ID) == "" || strings.TrimSpace(checkout.URL) == "" {
			return errors.New("provider returned an incomplete checkout")
		}
		if err := a.inTicketTx(ctx, due.TicketID, func(tx pgx.Tx) error {
			return attachCheckout(ctx, tx, due.TicketID, due.AttemptID, checkout)
		}); err != nil {
			return err
		}
		due.SessionID = checkout.ID
	}
	if !due.HoldEnded {
		return nil // The guest can still pay.
	}
	callCtx, cancel := context.WithTimeout(ctx, checkoutProviderWait)
	defer cancel()
	outcome, err := a.payments.EndCheckoutSession(callCtx, due.AccountID, due.SessionID)
	if errors.Is(err, errAccountGone) {
		return a.releaseUnreachableCheckout(ctx, due)
	}
	if err != nil {
		return err
	}
	if outcome.Session.ID != due.SessionID {
		return errors.New("provider returned another checkout")
	}
	// From here the result is handled like the provider's own callback, which may
	// also arrive. The checkout's ID stands in for the callback's. What it is for
	// comes from our own record: an organizer can edit the metadata of a checkout in
	// their account, and could name another workspace's event there.
	kind := stripe.EventTypeCheckoutSessionExpired
	if outcome.Paid {
		kind = stripe.EventTypeCheckoutSessionCompleted
	}
	raw, err := json.Marshal(map[string]any{
		"id": outcome.Session.ID, "object": "checkout.session", "payment_status": outcome.Session.PaymentStatus,
		"amount_total": outcome.Session.AmountTotal, "currency": outcome.Session.Currency,
		"metadata": map[string]string{"ticket_id": due.TicketID, "event_id": due.EventID, "checkout_attempt_id": due.AttemptID},
	})
	if err != nil {
		return err
	}
	return a.processStripeWebhookEvent(ctx, stripe.Event{ID: outcome.Session.ID, Account: due.AccountID, Type: kind, Data: &stripe.EventData{Raw: raw}})
}

func (a *App) releaseUncreatedCheckout(ctx context.Context, due dueCheckout) error {
	if !due.HoldEnded {
		return nil
	}
	return a.inTicketTx(ctx, due.TicketID, func(tx pgx.Tx) error {
		if err := cancelCheckout(ctx, tx, due.TicketID, due.AttemptID, ""); err != nil {
			return err
		}
		return a.audit(context.WithValue(ctx, txContextKey{}, tx), "", "ticket.payment_expired", "ticket", due.TicketID, map[string]any{
			"eventId": due.EventID, "paymentStatus": "cancelled", "checkoutCreated": false,
		})
	})
}

// releaseUnreachableCheckout frees the place of a checkout whose hold is over and
// whose account this app can no longer ask. The provider ended the checkout at the
// same time as the hold, or within the hour if cancelling the show cut the hold short.
// The guest may have paid before that, so it is listed for the people who handle money.
func (a *App) releaseUnreachableCheckout(ctx context.Context, due dueCheckout) error {
	return pgx.BeginFunc(ctx, a.db, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			select id from tickets
			where id = $1 and payment_status = 'pending' and stripe_checkout_session_id = $2
			for update
		`, due.TicketID, due.SessionID).Scan(new(string)); err != nil {
			return err
		}
		if err := cancelCheckout(ctx, tx, due.TicketID, due.AttemptID, due.SessionID); err != nil {
			return err
		}
		if _, err := a.recordStripeWebhookEvent(ctx, tx, string(stripe.EventTypeCheckoutSessionExpired), due.SessionID); err != nil {
			return err
		}
		if err := a.markPaymentProblem(ctx, tx, due.SessionID, "account_disconnected", due.TicketID, due.AttemptID, due.EventID, nil, ""); err != nil {
			return err
		}
		return auditTx(ctx, tx, "", "ticket.payment_expired", "ticket", due.TicketID, map[string]any{
			"eventId": due.EventID, "stripeCheckoutSessionId": due.SessionID, "paymentStatus": "cancelled", "accountDisconnected": true,
		})
	})
}

// inTicketTx locks a ticket that is still waiting for its checkout, in the same
// order as the provider's callbacks.
func (a *App) inTicketTx(ctx context.Context, ticketID string, change func(pgx.Tx) error) error {
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var locked string
	if err := tx.QueryRow(ctx, `
		select id from tickets
		where id = $1 and payment_status = 'pending' and stripe_checkout_session_id is null
		for update
	`, ticketID).Scan(&locked); err != nil {
		return err
	}
	if err := change(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
