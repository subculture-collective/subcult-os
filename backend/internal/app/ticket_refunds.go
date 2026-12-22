package app

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// This file owns refunds of ticket payments. ticket_refunds mirrors what the
// provider says about each refund, and only refunds that returned the whole
// payment change the ticket. See docs/development/ticket-refunds.md.

type refundStatus string

const (
	// We asked and have no answer yet.
	refundRequested refundStatus = "requested"
	// The provider accepted the refund but has not paid it out.
	refundHeld      refundStatus = "held"
	refundSucceeded refundStatus = "succeeded"
	refundFailed    refundStatus = "failed"
	// The organizer says they paid the guest back another way. The provider knows nothing of it.
	refundPaidBack refundStatus = "paid_back"
)

// Why a refund is held or failed.
const (
	refundLowBalance      = "low_balance"
	refundProcessing      = "processing"
	refundDisputed        = "disputed"
	refundAlreadyMade     = "already_refunded"
	refundPartlyMade      = "partly_refunded"
	refundAccountGone     = "account_disconnected"
	refundCardUnavailable = "card_unavailable"
	refundCancelled       = "cancelled"
	refundRefused         = "refused"
)

// refundRequest returns a checkout's whole payment to the guest. Two requests with
// the same RefundID must be identical, and give the same refund.
type refundRequest struct {
	// RefundID is the row in ticket_refunds.
	RefundID string
	// AccountID is where the checkout was made, or "" for the platform's account.
	AccountID   string
	SessionID   string
	AmountCents int
}

// refundRefusal is the reason why the provider made no refund.
type refundRefusal string

func (r refundRefusal) Error() string { return "refund refused: " + string(r) }

// paymentRefund is one refund as the provider reports it.
type paymentRefund struct {
	ID string
	// RequestID is the request of ours that made it, or "" for a refund made in the
	// provider's dashboard. Organizers can edit it, so it only finds rows of the
	// ticket that the payment belongs to.
	RequestID   string
	Status      refundStatus
	Reason      string
	AmountCents int64
}

type paidTicketDTO struct {
	ID            string           `json:"id"`
	DisplayName   *string          `json:"displayName"`
	Email         string           `json:"email"`
	AmountCents   int              `json:"amountCents"`
	Currency      string           `json:"currency"`
	PaymentStatus string           `json:"paymentStatus" enum:"paid,refunded"`
	CheckedInAt   *string          `json:"checkedInAt"`
	Refund        *ticketRefundDTO `json:"refund"`
	// CanRefund says whether asking for a refund may still send money.
	CanRefund bool `json:"canRefund"`
	// CanMarkPaidBack says whether the organizer can record that they paid the guest another way.
	CanMarkPaidBack bool `json:"canMarkPaidBack"`
}

// ticketRefundDTO sums up every refund of one payment.
type ticketRefundDTO struct {
	Status string `json:"status" enum:"requested,held,succeeded,failed,partly_refunded,paid_back"`
	// Reason says why the refund is held or failed.
	Reason      *string `json:"reason" enum:"low_balance,processing,disputed,already_refunded,partly_refunded,account_disconnected,card_unavailable,cancelled,refused"`
	AmountCents int     `json:"amountCents"`
	UpdatedAt   string  `json:"updatedAt"`
}

type ticketRefundRow struct {
	ID          string
	Status      refundStatus
	Reason      sql.NullString
	AmountCents int
	UpdatedAt   time.Time
	// AtProvider is false for a request that the provider refused or has not answered.
	AtProvider bool
}

// refundTotals adds up what has reached the guest and what is on its way.
func refundTotals(refunds []ticketRefundRow) (settled, held int) {
	for _, refund := range refunds {
		switch refund.Status {
		case refundSucceeded:
			settled += refund.AmountCents
		case refundHeld:
			held += refund.AmountCents
		}
	}
	return settled, held
}

// summarizeRefunds describes the refunds of a payment, newest first, or returns nil
// when there are none.
func summarizeRefunds(paid int, refunds []ticketRefundRow) *ticketRefundDTO {
	if len(refunds) == 0 {
		return nil
	}
	// summary takes the reason and time from the newest refund in the state from.
	summary := func(status string, from refundStatus, amount int) *ticketRefundDTO {
		refund := refunds[max(0, slices.IndexFunc(refunds, func(refund ticketRefundRow) bool { return refund.Status == from }))]
		return &ticketRefundDTO{Status: status, Reason: nullableString(refund.Reason), AmountCents: amount, UpdatedAt: refund.UpdatedAt.UTC().Format(time.RFC3339)}
	}
	settled, held := refundTotals(refunds)
	switch {
	case openRequest(refunds) != "":
		return summary(string(refundRequested), refundRequested, paid)
	case settled >= paid:
		return summary(string(refundSucceeded), refundSucceeded, settled)
	case slices.ContainsFunc(refunds, func(refund ticketRefundRow) bool { return refund.Status == refundPaidBack }):
		return summary(string(refundPaidBack), refundPaidBack, paid)
	case held > 0:
		return summary(string(refundHeld), refundHeld, settled+held)
	case settled > 0:
		return summary("partly_refunded", refundSucceeded, settled)
	default:
		return summary(string(refundFailed), refundFailed, refunds[0].AmountCents)
	}
}

// openRequest returns the ID of the request that the provider has not answered, or "".
func openRequest(refunds []ticketRefundRow) string {
	for _, refund := range refunds {
		if refund.Status == refundRequested {
			return refund.ID
		}
	}
	return ""
}

// failedForGood reports whether a refund did not reach the guest's card. The provider
// then refuses every later one.
func failedForGood(refunds []ticketRefundRow) bool {
	return slices.ContainsFunc(refunds, func(refund ticketRefundRow) bool {
		return refund.AtProvider && refund.Status == refundFailed && refund.Reason.String != refundCancelled
	})
}

// canRefund reports whether asking for a refund may still send money, given the summary
// of refunds.
func canRefund(paymentStatus string, summary *ticketRefundDTO, refunds []ticketRefundRow) bool {
	if summary == nil {
		return paymentStatus == "paid"
	}
	return summary.Status == string(refundRequested) || summary.Status == string(refundFailed) && !failedForGood(refunds)
}

// canMarkPaidBack reports whether the only way left is to pay the guest outside the
// provider. After a dispute the guest's bank may already have returned the money.
func canMarkPaidBack(eventStatus string, summary *ticketRefundDTO, refunds []ticketRefundRow) bool {
	return !eventStatusIsClosed(eventStatus) && summary != nil && summary.Status == string(refundFailed) && failedForGood(refunds) &&
		(summary.Reason == nil || *summary.Reason != refundDisputed)
}

// loadPaidTickets returns the event's paid tickets, or only ticketID when it is set.
func loadPaidTickets(ctx context.Context, tx pgx.Tx, eventID, ticketID string) ([]paidTicketDTO, error) {
	refunds := map[string][]ticketRefundRow{}
	rows, err := tx.Query(ctx, `
		select r.ticket_id, r.id, r.status, r.reason, r.amount_cents, r.updated_at, r.provider_refund_id is not null
		from ticket_refunds r join tickets t on t.id = r.ticket_id
		where t.event_id = $1 and ($2 = '' or t.id::text = $2)
		order by r.created_at desc
	`, eventID, ticketID)
	if err != nil {
		return nil, err
	}
	var id string
	var refund ticketRefundRow
	if _, err := pgx.ForEachRow(rows, []any{&id, &refund.ID, &refund.Status, &refund.Reason, &refund.AmountCents, &refund.UpdatedAt, &refund.AtProvider}, func() error {
		refunds[id] = append(refunds[id], refund)
		return nil
	}); err != nil {
		return nil, err
	}

	rows, err = tx.Query(ctx, `
		select t.id, t.display_name, t.email, t.amount_cents, t.currency, t.payment_status, t.checked_in_at, e.status
		from tickets t join events e on e.id = t.event_id
		where t.event_id = $1 and ($2 = '' or t.id::text = $2) and t.payment_status in ('paid', 'refunded')
		order by lower(coalesce(nullif(t.display_name, ''), t.email)), t.id
	`, eventID, ticketID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ticket paidTicketDTO, err error) {
		var checkedInAt sql.NullTime
		var eventStatus string
		err = row.Scan(&ticket.ID, &ticket.DisplayName, &ticket.Email, &ticket.AmountCents, &ticket.Currency, &ticket.PaymentStatus, &checkedInAt, &eventStatus)
		ticket.CheckedInAt = nullableTimeString(checkedInAt)
		ticket.Refund = summarizeRefunds(ticket.AmountCents, refunds[ticket.ID])
		ticket.CanRefund = canRefund(ticket.PaymentStatus, ticket.Refund, refunds[ticket.ID])
		ticket.CanMarkPaidBack = canMarkPaidBack(eventStatus, ticket.Refund, refunds[ticket.ID])
		return ticket, err
	})
}

func (a *App) handleListPaidTickets(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	var tickets []paidTicketDTO
	if err := a.runOperatorCommand(r, permFinance, ofEvent(r), func(tx pgx.Tx, _ string) (err error) {
		tickets, err = loadPaidTickets(r.Context(), tx, r.PathValue("eventID"), "")
		return err
	}); err != nil {
		writeCommandError(w, err, "could not load paid tickets")
		return
	}
	writeJSON(w, http.StatusOK, tickets)
}

// ofEvent is the find step of a command whose path names an event.
func ofEvent(r *http.Request) func(pgx.Tx) (string, error) {
	return func(tx pgx.Tx) (workspaceID string, err error) {
		if _, err := uuid.Parse(r.PathValue("eventID")); err != nil {
			return "", refuse(http.StatusNotFound, "event not found")
		}
		err = tx.QueryRow(r.Context(), `select workspace_id from events where id = $1`, r.PathValue("eventID")).Scan(&workspaceID)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", refuse(http.StatusNotFound, "event not found")
		}
		return workspaceID, err
	}
}

var refundRefusalText = map[string]string{
	refundDisputed:    "The guest disputed this payment with their bank, so it cannot be refunded. Respond to the dispute in Stripe.",
	refundAlreadyMade: "This payment was already refunded.",
	refundPartlyMade:  "Part of this payment was already refunded in Stripe. Refund the rest there.",
	refundAccountGone: "The Stripe account that took this payment is no longer connected. Refund the guest in that account.",
	refundRefused:     "Stripe refused this refund. Open the payment in Stripe to see why.",
}

// handleRefundTicket refunds a ticket's whole payment. While a request has no answer,
// asking again repeats it and gives the same refund. While the provider holds a refund,
// asking again only checks on it.
func (a *App) handleRefundTicket(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	ctx, ticketID := r.Context(), r.PathValue("ticketID")
	var request refundRequest
	if err := a.runOperatorCommand(r, permFinance, ofEvent(r), func(tx pgx.Tx, actorID string) (err error) {
		if a.payments == nil {
			return refuse(http.StatusServiceUnavailable, "payments are not turned on here")
		}
		request, err = prepareRefund(ctx, tx, r.PathValue("eventID"), ticketID, actorID)
		return err
	}); err != nil {
		writeCommandError(w, err, "could not refund this ticket")
		return
	}

	const unclear = "Stripe did not answer, so we do not know yet whether the refund was made. Try again in a minute. That will not refund the guest twice."
	// Leaving the page does not stop a refund, so its answer is still wanted.
	ctx = context.WithoutCancel(ctx)
	callCtx, cancel := context.WithTimeout(ctx, checkoutProviderWait)
	defer cancel()
	var refusal refundRefusal
	if request.RefundID != "" {
		// Without a clear answer the list below may still show the refund.
		if err := a.payments.RefundCheckout(callCtx, request); err != nil {
			errors.As(err, &refusal)
		}
	}
	refunds, err := a.payments.CheckoutRefunds(callCtx, request.AccountID, request.SessionID)
	switch {
	case refusal == refundAccountGone || err == nil:
	case errors.Is(err, errAccountGone):
		writeError(w, http.StatusConflict, refundRefusalText[refundAccountGone])
		return
	default:
		// A refusal is not stored either: the refund may be an earlier one of ours.
		writeError(w, http.StatusBadGateway, unclear)
		return
	}

	saveCtx, cancelSave := context.WithTimeout(ctx, 5*time.Second)
	defer cancelSave()
	var tickets []paidTicketDTO
	var refused bool
	if err := pgx.BeginFunc(saveCtx, a.db, func(tx pgx.Tx) error {
		ticket, err := lockPaidTicket(saveCtx, tx, request.SessionID)
		if err != nil {
			return err
		}
		if _, err := recordRefunds(saveCtx, tx, ticket, refunds, ""); err != nil {
			return err
		}
		if refusal != "" {
			if refused, err = failRequest(saveCtx, tx, ticket, request.RefundID, string(refusal)); err != nil {
				return err
			}
		}
		tickets, err = loadPaidTickets(saveCtx, tx, ticket.EventID, ticket.ID)
		return err
	}); err != nil || len(tickets) != 1 {
		writeError(w, http.StatusInternalServerError, "could not save what became of the refund")
		return
	}
	if refused {
		writeError(w, http.StatusConflict, refundRefusalText[string(refusal)])
		return
	}
	if refund := tickets[0].Refund; refund != nil && refund.Status == string(refundRequested) {
		writeError(w, http.StatusBadGateway, unclear)
		return
	}
	writeJSON(w, http.StatusOK, tickets[0])
}

// prepareRefund stores the request before the provider is asked, so that a repeated
// one is the same. RefundID is empty when the provider already has the refund and
// only has to be asked what became of it.
func prepareRefund(ctx context.Context, tx pgx.Tx, eventID, ticketID, actorID string) (refundRequest, error) {
	var request refundRequest
	if _, err := uuid.Parse(ticketID); err != nil {
		return request, refuse(http.StatusNotFound, "ticket not found")
	}
	var paymentStatus, currency string
	err := tx.QueryRow(ctx, `
		select t.payment_status, t.amount_cents, t.currency, coalesce(t.stripe_checkout_session_id, ''), coalesce(a.provider_account_id, '')
		from tickets t left join payment_checkout_attempts a on a.ticket_id = t.id
		where t.id = $1 and t.event_id = $2
		for update of t
	`, ticketID, eventID).Scan(&paymentStatus, &request.AmountCents, &currency, &request.SessionID, &request.AccountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return request, refuse(http.StatusNotFound, "ticket not found")
	}
	if err != nil {
		return request, err
	}
	if (paymentStatus != "paid" && paymentStatus != "refunded") || request.SessionID == "" {
		return request, refuse(http.StatusConflict, "This ticket has no payment to refund.")
	}
	refunds, err := loadTicketRefunds(ctx, tx, ticketID)
	if err != nil {
		return request, err
	}
	request.RefundID = openRequest(refunds)
	summary := summarizeRefunds(request.AmountCents, refunds)
	repeated := request.RefundID != "" || summary != nil && summary.Status == string(refundHeld)
	switch {
	case repeated:
	case !canRefund(paymentStatus, summary, refunds):
		text := refundRefusalText[refundAlreadyMade]
		if summary != nil && summary.Status == "partly_refunded" {
			text = refundRefusalText[refundPartlyMade]
		} else if summary != nil && summary.Status == string(refundPaidBack) {
			text = "This guest was already paid back outside Stripe."
		} else if summary != nil && summary.Status == string(refundFailed) {
			text = "Stripe could not return this payment and will not try again. Pay the guest back another way."
			if summary.Reason != nil && *summary.Reason == refundDisputed {
				text = refundRefusalText[refundDisputed]
			}
		}
		return request, refuse(http.StatusConflict, text)
	default:
		if err := tx.QueryRow(ctx, `
			insert into ticket_refunds (ticket_id, requested_by_person_id, amount_cents, status)
			values ($1, $2, $3, 'requested') returning id
		`, ticketID, actorID, request.AmountCents).Scan(&request.RefundID); err != nil {
			return request, err
		}
	}
	return request, auditTx(ctx, tx, actorID, "ticket.refund_requested", "ticket", ticketID, map[string]any{
		"eventId": eventID, "refundId": request.RefundID, "stripeCheckoutSessionId": request.SessionID,
		"amountCents": request.AmountCents, "currency": currency, "repeated": repeated,
	})
}

// handleTicketPaidBack cancels a ticket whose guest the organizer paid back outside the
// provider, because the refund failed there for good. It moves no money.
func (a *App) handleTicketPaidBack(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	ctx, eventID, ticketID := r.Context(), r.PathValue("eventID"), r.PathValue("ticketID")
	var tickets []paidTicketDTO
	if err := a.runOperatorCommand(r, permFinance, ofEvent(r), func(tx pgx.Tx, actorID string) (err error) {
		if err := markPaidBack(ctx, tx, eventID, ticketID, actorID); err != nil {
			return err
		}
		tickets, err = loadPaidTickets(ctx, tx, eventID, ticketID)
		return err
	}); err != nil || len(tickets) != 1 {
		writeCommandError(w, err, "could not mark this guest as paid back")
		return
	}
	writeJSON(w, http.StatusOK, tickets[0])
}

// markPaidBack changes nothing when the guest is already marked.
func markPaidBack(ctx context.Context, tx pgx.Tx, eventID, ticketID, actorID string) error {
	if _, err := uuid.Parse(ticketID); err != nil {
		return refuse(http.StatusNotFound, "ticket not found")
	}
	var sessionID string
	err := tx.QueryRow(ctx, `select coalesce(stripe_checkout_session_id, '') from tickets where id = $1 and event_id = $2`, ticketID, eventID).Scan(&sessionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return refuse(http.StatusNotFound, "ticket not found")
	}
	if err != nil {
		return err
	}
	if sessionID == "" {
		return refuse(http.StatusConflict, "This ticket has no payment to refund.")
	}
	ticket, err := lockPaidTicket(ctx, tx, sessionID)
	if err != nil {
		return err
	}
	refunds, err := loadTicketRefunds(ctx, tx, ticketID)
	if err != nil {
		return err
	}
	summary := summarizeRefunds(ticket.AmountCents, refunds)
	switch {
	case summary != nil && summary.Status == string(refundPaidBack):
		return nil
	case eventStatusIsClosed(ticket.EventStatus):
		return refuse(http.StatusConflict, "This event has closed, so its tickets no longer change.")
	case !canMarkPaidBack(ticket.EventStatus, summary, refunds):
		return refuse(http.StatusConflict, "This is only for a guest whom Stripe could not pay back.")
	}
	if _, err := tx.Exec(ctx, `
		insert into ticket_refunds (ticket_id, requested_by_person_id, amount_cents, status) values ($1, $2, $3, 'paid_back')
	`, ticketID, actorID, ticket.AmountCents); err != nil {
		return err
	}
	// It is refunded already when the refund failed only after it had succeeded.
	if _, err := tx.Exec(ctx, `update tickets set payment_status = 'refunded' where id = $1 and payment_status = 'paid'`, ticketID); err != nil {
		return err
	}
	return auditTx(ctx, tx, actorID, "ticket.paid_back_outside", "ticket", ticketID, map[string]any{
		"eventId": eventID, "stripeCheckoutSessionId": sessionID, "amountCents": ticket.AmountCents, "currency": ticket.Currency,
	})
}

func loadTicketRefunds(ctx context.Context, tx pgx.Tx, ticketID string) ([]ticketRefundRow, error) {
	rows, err := tx.Query(ctx, `
		select id, status, reason, amount_cents, updated_at, provider_refund_id is not null from ticket_refunds
		where ticket_id = $1 order by created_at desc
	`, ticketID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ticketRefundRow])
}

// lockPaidTicket finds and locks the ticket that a checkout paid for, and its event, so
// that a report made at the same time counts the ticket before or after the refund.
func lockPaidTicket(ctx context.Context, tx pgx.Tx, sessionID string) (ticket webhookTicketRow, err error) {
	err = tx.QueryRow(ctx, `
		select t.id, t.event_id, t.amount_cents, t.currency, t.payment_status, t.stripe_checkout_session_id, e.status
		from tickets t join events e on e.id = t.event_id
		where t.stripe_checkout_session_id = $1
		for update
	`, sessionID).Scan(&ticket.ID, &ticket.EventID, &ticket.AmountCents, &ticket.Currency, &ticket.PaymentStatus, &ticket.StripeCheckoutSessionID, &ticket.EventStatus)
	return ticket, err
}

// recordRefunds stores what the provider says about a payment's refunds, newest
// first, and marks the ticket refunded once the whole payment has gone back. The
// caller has locked the ticket, which is paid or refunded. A refund only ever moves
// forward, so an answer that arrives late cannot undo a newer one.
//
// It returns what is new: "refunded", "refund_held", "refund_failed", "partly_refunded",
// "refunded_after_close" when that refund was made at the provider, or "" when nothing is.
func recordRefunds(ctx context.Context, tx pgx.Tx, ticket webhookTicketRow, refunds []paymentRefund, noticeID string) (string, error) {
	changed := map[refundStatus]bool{}
	madeInStripe := false
	for _, refund := range slices.Backward(refunds) {
		var askedHere bool
		err := tx.QueryRow(ctx, `
			update ticket_refunds
			set provider_refund_id = $3, status = $4, reason = nullif($5, ''), amount_cents = $6, updated_at = clock_timestamp()
			where ticket_id = $1 and (provider_refund_id = $3 or (provider_refund_id is null and id::text = $2))
			  and (array_position(array['requested', 'held', 'succeeded', 'failed'], status) < array_position(array['requested', 'held', 'succeeded', 'failed'], $4)
			    or (status = 'held' and $4 = 'held' and reason is distinct from $5))
			returning requested_by_person_id is not null
		`, ticket.ID, refund.RequestID, refund.ID, string(refund.Status), refund.Reason, refund.AmountCents).Scan(&askedHere)
		if errors.Is(err, pgx.ErrNoRows) {
			err = tx.QueryRow(ctx, `
				insert into ticket_refunds (ticket_id, provider_refund_id, status, reason, amount_cents)
				values ($1, $2, $3, nullif($4, ''), $5) on conflict (provider_refund_id) do nothing
				returning false
			`, ticket.ID, refund.ID, string(refund.Status), refund.Reason, refund.AmountCents).Scan(&askedHere)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return "", err
		}
		changed[refund.Status] = true
		madeInStripe = madeInStripe || !askedHere
	}
	rows, err := loadTicketRefunds(ctx, tx, ticket.ID)
	if err != nil {
		return "", err
	}
	settled, held := refundTotals(rows)
	if settled+held >= ticket.AmountCents {
		// Nothing is left for a request that the provider has not seen.
		if _, err := tx.Exec(ctx, `
			update ticket_refunds set status = 'failed', reason = $2, updated_at = clock_timestamp()
			where ticket_id = $1 and status = 'requested'
		`, ticket.ID, refundAlreadyMade); err != nil {
			return "", err
		}
	}
	audit := func(action string) error {
		details := map[string]any{"eventId": ticket.EventID, "stripeCheckoutSessionId": ticket.StripeCheckoutSessionID}
		if noticeID != "" {
			details["stripeEventId"] = noticeID
		}
		return auditTx(ctx, tx, "", action, "ticket", ticket.ID, details)
	}
	switch {
	case settled >= ticket.AmountCents && ticket.PaymentStatus == "paid" && !eventStatusIsClosed(ticket.EventStatus):
		if _, err := tx.Exec(ctx, `update tickets set payment_status = 'refunded' where id = $1 and payment_status = 'paid'`, ticket.ID); err != nil {
			return "", err
		}
		return "refunded", audit("ticket.payment_refunded")
	case len(changed) == 0:
		return "", nil
	case settled >= ticket.AmountCents && ticket.PaymentStatus == "paid":
		result := ""
		if madeInStripe {
			result = "refunded_after_close"
		}
		return result, audit("ticket.payment_refunded")
	case settled >= ticket.AmountCents:
		return "", nil
	case changed[refundFailed]:
		return "refund_failed", audit("ticket.refund_failed")
	case changed[refundSucceeded]:
		return "partly_refunded", nil
	default:
		return "refund_held", nil
	}
}

// failRequest closes a request that the provider refused. It reports false when the
// refund turned out to have been made after all.
func failRequest(ctx context.Context, tx pgx.Tx, ticket webhookTicketRow, refundID, reason string) (bool, error) {
	tag, err := tx.Exec(ctx, `
		update ticket_refunds set status = 'failed', reason = $2, updated_at = clock_timestamp()
		where id = $1 and provider_refund_id is null
	`, refundID, reason)
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	return true, auditTx(ctx, tx, "", "ticket.refund_failed", "ticket", ticket.ID, map[string]any{
		"eventId": ticket.EventID, "refundId": refundID, "reason": reason,
	})
}
