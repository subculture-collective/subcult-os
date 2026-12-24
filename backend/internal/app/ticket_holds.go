package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// This file owns how a ticket is taken and how its checkout moves on. Callers
// lock the event with lockEventForTickets, then take one ticket with takeTicket.
// A paid ticket then has a checkout attempt:
//
//	creating   the provider has not answered yet
//	ready      the guest can pay
//	unknown    we cannot tell what the provider did yet
//	fulfilled  the guest paid
//	expired    the ticket is cancelled and its place is free
//
// Every hold ends: checkout_settlement.go asks the provider about unclear
// attempts and ends checkouts that were not paid in time.
//
// Nothing else inserts tickets or changes a checkout attempt's status.

type ticketKind int

const (
	freeTicket ticketKind = iota // a guest reserves on a free event
	paidTicket                   // a guest starts a checkout on a fixed-price event
	testTicket                   // an operator adds one to any event
)

// ticketRefusal is a reply for the person asking for a ticket.
type ticketRefusal struct {
	status  int
	message string
}

func (e *ticketRefusal) Error() string { return e.message }

func writeTicketRefusal(w http.ResponseWriter, err error) {
	var refusal *ticketRefusal
	if errors.As(err, &refusal) {
		writeError(w, refusal.status, refusal.message)
		return
	}
	writeError(w, http.StatusInternalServerError, "could not create ticket")
}

// lockEventForTickets locks the event until tx ends, so tickets are taken one at
// a time. It does not count tickets: see countHeldTickets.
func lockEventForTickets(ctx context.Context, tx pgx.Tx, kind ticketKind, slugOrID string) (eventRow, error) {
	condition := publicEventMatch + ` and e.status = 'published'`
	if kind == testTicket {
		condition = `e.id = $1`
	}
	var event eventRow
	err := tx.QueryRow(ctx, `
		select e.id, e.workspace_id, e.title, e.starts_at, e.ends_at, e.time_zone, e.location_display, e.ticket_allocation, e.pricing_mode, e.ticket_price_cents, e.ticket_currency, e.refund_note, e.public_slug, e.status
		from events e
		where `+condition+`
		for update
	`, slugOrID).Scan(&event.ID, &event.WorkspaceID, &event.Title, &event.StartsAt, &event.EndsAt, &event.TimeZone, &event.LocationDisplay, &event.TicketAllocation, &event.PricingMode, &event.TicketPriceCents, &event.TicketCurrency, &event.RefundNote, &event.PublicSlug, &event.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return eventRow{}, &ticketRefusal{http.StatusNotFound, "event not found"}
	}
	if err != nil {
		return eventRow{}, &ticketRefusal{http.StatusInternalServerError, "could not load event"}
	}
	return event, nil
}

// maxTicketsPerAddress is how many tickets of one show an email address can get, so that one
// person cannot take them all. A free ticket that was given back still counts: each one sends
// two emails to an address that may not belong to the person who asked.
const maxTicketsPerAddress = 10

// countHeldTickets counts the event's tickets, and those that one address got. It runs after
// the caller has locked the event row. It must be a
// separate statement: a statement that began before it waited on that row lock
// can otherwise keep a snapshot from before the previous reservation's commit.
func countHeldTickets(ctx context.Context, tx pgx.Tx, eventID, email string) (held, byAddress int, err error) {
	err = tx.QueryRow(ctx, `
		select count(*) filter (where payment_status not in ('cancelled', 'refunded')),
		       count(*) filter (where email = $2 and (payment_status not in ('cancelled', 'refunded') or amount_cents = 0))
		from tickets
		where event_id = $1
	`, eventID, email).Scan(&held, &byAddress)
	return held, byAddress, err
}

// takeTicket adds one ticket to an event that lockEventForTickets has locked in
// tx, or refuses.
func takeTicket(ctx context.Context, tx pgx.Tx, event eventRow, kind ticketKind, email string, displayName *string, now time.Time) (ticketRow, error) {
	held, byAddress, err := countHeldTickets(ctx, tx, event.ID, email)
	if err != nil {
		return ticketRow{}, &ticketRefusal{http.StatusInternalServerError, "could not load ticket capacity"}
	}
	pricing := strings.ToLower(strings.TrimSpace(event.PricingMode))
	switch {
	case eventStatusIsClosed(event.Status):
		return ticketRow{}, &ticketRefusal{http.StatusConflict, "this event is closed, so its tickets are counted"}
	case kind != testTicket && event.isOver(now):
		return ticketRow{}, &ticketRefusal{http.StatusConflict, "this show is over, so its tickets are no longer on sale"}
	case kind == paidTicket && pricing != "fixed":
		return ticketRow{}, &ticketRefusal{http.StatusConflict, "paid checkout is only available for fixed-price events"}
	case ticketJourneyIsFull(event.TicketAllocation, held):
		return ticketRow{}, &ticketRefusal{http.StatusConflict, "event is full"}
	case kind != testTicket && byAddress >= maxTicketsPerAddress:
		return ticketRow{}, &ticketRefusal{http.StatusConflict, fmt.Sprintf("this email address already got %d tickets for this show, and that is the most it can have", byAddress)}
	case kind == freeTicket && pricing != "free":
		return ticketRow{}, &ticketRefusal{http.StatusConflict, "paid checkout is required for this event"}
	}

	paymentStatus, amountCents, currency, policy, failed := "free", 0, event.TicketCurrency, "", "could not create ticket"
	switch kind {
	case freeTicket:
		currency = "usd"
	case paidTicket:
		paymentStatus, amountCents, policy = "pending", event.TicketPriceCents, event.refundPolicy()
	case testTicket:
		failed = "could not create test ticket"
	}
	code, err := newTicketCode()
	if err != nil {
		return ticketRow{}, &ticketRefusal{http.StatusInternalServerError, "could not create ticket code"}
	}
	var ticket ticketRow
	if err := tx.QueryRow(ctx, `
		insert into tickets (event_id, email, display_name, code, status, payment_status, amount_cents, currency, refund_policy)
		values ($1, $2, $3, $4, 'reserved', $5, $6, $7, $8)
		returning id, event_id, email, display_name, code, status, payment_status, amount_cents, currency, checked_in_at
	`, event.ID, email, displayName, code, paymentStatus, amountCents, currency, policy).Scan(&ticket.ID, &ticket.EventID, &ticket.Email, &ticket.DisplayName, &ticket.Code, &ticket.Status, &ticket.PaymentStatus, &ticket.AmountCents, &ticket.Currency, &ticket.CheckedInAt); err != nil {
		return ticketRow{}, &ticketRefusal{http.StatusInternalServerError, failed}
	}
	return ticket, nil
}

// openCheckoutAttempt records that a checkout is about to be created and returns
// the complete request. Commit it before calling the provider. The request is
// kept as sent, because the provider refuses a repeat that differs.
func openCheckoutAttempt(ctx context.Context, tx pgx.Tx, request checkoutSessionRequest, purchaseIntentKey string) (checkoutSessionRequest, error) {
	request.ExpiresAt = time.Now().Add(checkoutHoldLifetime).UTC().Truncate(time.Second)
	if err := tx.QueryRow(ctx, `
		insert into payment_checkout_attempts (ticket_id, provider, provider_idempotency_key, purchase_intent_key, hold_expires_at, provider_account_id)
		values ($1, 'stripe', 'checkout-attempt-' || gen_random_uuid()::text, $2, $3, nullif($4, ''))
		returning id, provider_idempotency_key
	`, request.TicketID, purchaseIntentKey, request.ExpiresAt, request.AccountID).Scan(&request.CheckoutAttemptID, &request.ProviderIdempotencyKey); err != nil {
		return checkoutSessionRequest{}, err
	}
	sent, err := json.Marshal(request)
	if err != nil {
		return checkoutSessionRequest{}, err
	}
	_, err = tx.Exec(ctx, `update payment_checkout_attempts set provider_request = $2 where id = $1`, request.CheckoutAttemptID, sent)
	return request, err
}

// attachCheckout stores the checkout the provider returned. It fails if the
// attempt is no longer waiting for one.
func attachCheckout(ctx context.Context, tx pgx.Tx, ticketID, attemptID string, checkout checkoutSessionResponse) error {
	var attached string
	if err := tx.QueryRow(ctx, `
		update payment_checkout_attempts a
		set provider_session_id = $2, provider_checkout_url = $3, status = 'ready', ready_at = now(), updated_at = now(), last_error_code = null
		where a.id = $1 and a.ticket_id = $4 and a.provider = 'stripe'
		  and a.status in ('creating', 'unknown')
		returning a.id
	`, attemptID, checkout.ID, checkout.URL, ticketID).Scan(&attached); err != nil {
		return err
	}
	return setTicketCheckout(ctx, tx, ticketID, checkout.ID)
}

// attachCheckoutFromWebhook stores a checkout first heard of from the provider's
// callback. The caller has locked the ticket and attempt and matched them to it.
func attachCheckoutFromWebhook(ctx context.Context, tx pgx.Tx, ticketID, attemptID, sessionID string) error {
	if _, err := tx.Exec(ctx, `update payment_checkout_attempts set provider_session_id = $2, status = 'ready', ready_at = coalesce(ready_at, now()), updated_at = now() where id = $1`, attemptID, sessionID); err != nil {
		return err
	}
	return setTicketCheckout(ctx, tx, ticketID, sessionID)
}

func setTicketCheckout(ctx context.Context, tx pgx.Tx, ticketID, sessionID string) error {
	_, err := tx.Exec(ctx, `update tickets set stripe_checkout_session_id = $2 where id = $1 and stripe_checkout_session_id is null`, ticketID, sessionID)
	return err
}

// completeCheckout marks the ticket paid. attemptID is empty for tickets from
// before checkout attempts were recorded.
func completeCheckout(ctx context.Context, tx pgx.Tx, ticketID, attemptID, sessionID string) error {
	if _, err := tx.Exec(ctx, `
		update tickets
		set payment_status = 'paid',
		    paid_at = $2
		where id = $1
		  and payment_status = 'pending'
		  and stripe_checkout_session_id = $3
	`, ticketID, time.Now().UTC(), sessionID); err != nil {
		return err
	}
	if attemptID == "" {
		return nil
	}
	_, err := tx.Exec(ctx, `update payment_checkout_attempts set status = 'fulfilled', provider_request = null, terminal_at = now(), updated_at = now() where id = $1`, attemptID)
	return err
}

// cancelCheckout cancels the ticket, which frees its place. sessionID is empty
// when the provider never created a checkout.
func cancelCheckout(ctx context.Context, tx pgx.Tx, ticketID, attemptID, sessionID string) error {
	if _, err := tx.Exec(ctx, `update tickets set stripe_checkout_session_id = nullif($2, ''), payment_status = 'cancelled' where id = $1`, ticketID, sessionID); err != nil {
		return err
	}
	if attemptID == "" {
		return nil
	}
	_, err := tx.Exec(ctx, `update payment_checkout_attempts set provider_session_id = nullif($2, ''), status = 'expired', provider_request = null, terminal_at = now(), updated_at = now() where id = $1`, attemptID, sessionID)
	return err
}

// markCheckoutAttemptUnknown keeps the ticket held, because the provider may have
// created the checkout. It runs even if the request was cancelled.
func (a *App) markCheckoutAttemptUnknown(ctx context.Context, attemptID, errorCode string) {
	if a.db == nil || strings.TrimSpace(attemptID) == "" {
		return
	}
	reconcileCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_, _ = a.db.Exec(reconcileCtx, `
		update payment_checkout_attempts
		set status = 'unknown', unknown_at = now(), updated_at = now(), last_error_code = $2
		where id = $1 and status in ('creating', 'ready', 'unknown')
	`, attemptID, errorCode)
}
