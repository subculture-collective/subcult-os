package app

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// paymentProblemDTO is one provider callback that could not be matched to a
// ticket. The client puts the reason into words.
type paymentProblemDTO struct {
	// ID is the provider's own event ID, which finds the payment in Stripe.
	ID         string `json:"id"`
	Reason     string `json:"reason" enum:"missing_ticket_or_session,invalid_ticket,unknown_ticket,invalid_attempt,missing_attempt,unknown_attempt,attempt_mismatch,session_mismatch,event_closed,payment_not_paid,amount_mismatch,currency_mismatch,payment_tuple_mismatch,ticket_not_pending,paid_after_release,partly_refunded,refund_failed,disputed,refunded_after_close,account_disconnected"`
	ReceivedAt string `json:"receivedAt"`
	// AmountReceivedCents is null when the provider did not report a payment.
	AmountReceivedCents *int64                   `json:"amountReceivedCents"`
	Currency            *string                  `json:"currency"`
	Ticket              *paymentProblemTicketDTO `json:"ticket"`
	// HandledAt is null while the problem still needs someone.
	HandledAt *string `json:"handledAt"`
	// HandledBy is null when that person has given no name.
	HandledBy *string `json:"handledBy"`
}

type paymentProblemHandledRequest struct {
	// Handled is false to put the problem back.
	Handled *bool `json:"handled"`
}

type paymentProblemTicketDTO struct {
	ID            string  `json:"id"`
	DisplayName   *string `json:"displayName"`
	PaymentStatus string  `json:"paymentStatus" enum:"free,pending,paid,cancelled,refunded"`
	AmountCents   int     `json:"amountCents"`
	Currency      string  `json:"currency"`
}

func (a *App) handleListPaymentProblems(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	event, err := a.loadEventDetails(r.Context(), r.PathValue("eventID"))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "event not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not load event")
		return
	}
	if _, ok := a.requirePermission(r, event.WorkspaceID, permFinance); !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}

	problems, err := loadPaymentProblems(r.Context(), a.db, event.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load payment problems")
		return
	}
	writeJSON(w, http.StatusOK, problems)
}

// handlePaymentProblemHandled records that someone has dealt with a problem, or puts it
// back. It answers with the event's whole list.
func (a *App) handlePaymentProblemHandled(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	var req paymentProblemHandledRequest
	if err := decodeJSON(r, &req); err != nil || req.Handled == nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	ctx, eventID, problemID := r.Context(), r.PathValue("eventID"), r.PathValue("problemID")
	var problems []paymentProblemDTO
	if err := a.runOperatorCommand(r, permFinance, ofEvent(r), func(tx pgx.Tx, actorID string) (err error) {
		if err := setPaymentProblemHandled(ctx, tx, eventID, problemID, actorID, *req.Handled); err != nil {
			return err
		}
		problems, err = loadPaymentProblems(ctx, tx, eventID)
		return err
	}); err != nil {
		writeCommandError(w, err, "could not change this payment problem")
		return
	}
	writeJSON(w, http.StatusOK, problems)
}

// setPaymentProblemHandled keeps the first person and time when it is already handled.
func setPaymentProblemHandled(ctx context.Context, tx pgx.Tx, eventID, problemID, actorID string, handled bool) error {
	var was bool
	err := tx.QueryRow(ctx, `
		select handled_at is not null from payment_webhook_events
		where id = $1 and event_id = $2 and outcome = 'anomalous'
		for update
	`, problemID, eventID).Scan(&was)
	if errors.Is(err, pgx.ErrNoRows) {
		return refuse(http.StatusNotFound, "payment problem not found")
	}
	if err != nil || was == handled {
		return err
	}
	action := "event.payment_problem_handled"
	if !handled {
		action = "event.payment_problem_reopened"
	}
	if _, err := tx.Exec(ctx, `
		update payment_webhook_events
		set handled_at = case when $2 then now() end, handled_by_person_id = case when $2 then $3::uuid end
		where id = $1
	`, problemID, handled, actorID); err != nil {
		return err
	}
	return auditTx(ctx, tx, actorID, action, "event", eventID, map[string]any{"stripeReference": problemID})
}

func loadPaymentProblems(ctx context.Context, q staffingQuerier, eventID string) ([]paymentProblemDTO, error) {
	rows, err := q.Query(ctx, `
		select p.id, p.outcome_reason, p.processed_at, p.amount_received_cents, p.received_currency,
		       t.id, t.display_name, t.payment_status, t.amount_cents, t.currency,
		       p.handled_at, nullif(btrim(h.display_name), '')
		from payment_webhook_events p
		left join tickets t on t.id = p.ticket_id
		left join people h on h.id = p.handled_by_person_id
		where p.event_id = $1 and p.outcome = 'anomalous'
		  and not (p.outcome_reason = 'refund_failed' and exists (select 1 from ticket_refunds r where r.ticket_id = t.id and r.status = 'paid_back'))
		order by p.processed_at desc, p.id
	`, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	problems := []paymentProblemDTO{}
	for rows.Next() {
		var problem paymentProblemDTO
		var ticket paymentProblemTicketDTO
		var receivedAt time.Time
		var handledAt sql.NullTime
		var ticketID, paymentStatus, currency sql.NullString
		var amount sql.NullInt64
		if err := rows.Scan(&problem.ID, &problem.Reason, &receivedAt, &problem.AmountReceivedCents, &problem.Currency,
			&ticketID, &ticket.DisplayName, &paymentStatus, &amount, &currency, &handledAt, &problem.HandledBy); err != nil {
			return nil, err
		}
		problem.ReceivedAt = receivedAt.UTC().Format(time.RFC3339)
		problem.HandledAt = nullableTimeString(handledAt)
		if ticketID.Valid {
			ticket.ID, ticket.PaymentStatus = ticketID.String, paymentStatus.String
			ticket.AmountCents, ticket.Currency = int(amount.Int64), currency.String
			problem.Ticket = &ticket
		}
		problems = append(problems, problem)
	}
	return problems, rows.Err()
}

// paymentProblemAdvice tells the people who handle money what happened and what to do. It
// is empty when nobody has to act: no money arrived, or someone refunded it in Stripe.
func paymentProblemAdvice(reason string, received *int64) string {
	switch reason {
	case "disputed":
		return "A guest disputed their payment with their bank. Answer the dispute in Stripe before the deadline it shows. Without an answer the guest gets the money."
	case "refund_failed":
		return "A refund failed, so the guest does not have all their money back. Find their ticket under Paid tickets on the event page to see what you can do."
	case "account_disconnected":
		return "The Stripe account was disconnected while a guest was at checkout, so we could not ask whether they paid. Their ticket was released. If they did pay, refund them in Stripe."
	case "partly_refunded", "refunded_after_close":
		return ""
	}
	if received == nil {
		return ""
	}
	switch reason {
	case "paid_after_release":
		return "A guest's payment arrived after their ticket had been released, so they paid and have no ticket. If you cannot let them in, refund them in Stripe."
	case "event_closed":
		return "A guest's payment arrived after the event had closed, so they paid and have no ticket. Refund them in Stripe."
	}
	return "A guest paid, but we could not match the payment to a ticket that was waiting for it. Look at the payment in Stripe and decide whether to refund it."
}

// emailPaymentProblem tells everyone who may handle the workspace's money. It does not name
// the guest: the event page does, for people who may see it. A problem of no event reaches
// nobody here; ops-status counts it for the person who runs the site.
func (a *App) emailPaymentProblem(ctx context.Context, tx pgx.Tx, reference, reason, eventID string, received *int64) error {
	advice := paymentProblemAdvice(reason, received)
	if advice == "" || eventID == "" {
		return nil
	}
	var roles []string
	for role := range rolePermissions {
		if roleHasPermission(role, permFinance) {
			roles = append(roles, role)
		}
	}
	rows, err := tx.Query(ctx, `
		select distinct lower(btrim(p.email)), e.title, w.name
		from events e
		join workspaces w on w.id = e.workspace_id
		join workspace_members m on m.workspace_id = w.id
		join people p on p.id = m.person_id
		where e.id = $1 and m.role = any($2) and m.removed_at is null and m.revoked_at is null
		  and (m.expires_at is null or m.expires_at > now())
		order by 1
	`, eventID, roles)
	if err != nil {
		return err
	}
	type recipient struct{ Email, Title, Workspace string }
	recipients, err := pgx.CollectRows(rows, pgx.RowToStructByPos[recipient])
	if err != nil {
		return err
	}
	for _, to := range recipients {
		title := strings.Join(strings.Fields(to.Title), " ")
		if _, err := a.enqueueEmailTx(ctx, tx, consentPurposeTransactional, outgoingEmail{
			Recipient: to.Email, Subject: "Payment problem: " + title, RelatedType: "payment_problem", RelatedID: eventID,
			Body: "There is a problem with a payment for " + title + ".\n\n" + advice +
				"\n\nThe event page lists it under Payment problems:\n" + strings.TrimRight(a.config.PublicWebURL, "/") + "/events/" + eventID +
				"\nWhen you have dealt with it, mark it as handled there, so that the others know." +
				"\n\nStripe reference: " + reference +
				"\nIf you cannot sign in to the Stripe account that took the payment, ask the people who run this site." +
				"\n\nYou get this email because you can handle money in " + strings.Join(strings.Fields(to.Workspace), " ") + ".",
		}); err != nil {
			return err
		}
	}
	return nil
}
