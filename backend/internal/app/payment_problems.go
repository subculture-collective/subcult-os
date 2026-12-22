package app

import (
	"database/sql"
	"errors"
	"net/http"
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

	rows, err := a.db.Query(r.Context(), `
		select p.id, p.outcome_reason, p.processed_at, p.amount_received_cents, p.received_currency,
		       t.id, t.display_name, t.payment_status, t.amount_cents, t.currency
		from payment_webhook_events p
		left join tickets t on t.id = p.ticket_id
		where p.event_id = $1 and p.outcome = 'anomalous'
		  and not (p.outcome_reason = 'refund_failed' and exists (select 1 from ticket_refunds r where r.ticket_id = t.id and r.status = 'paid_back'))
		order by p.processed_at desc, p.id
	`, event.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load payment problems")
		return
	}
	defer rows.Close()

	problems := []paymentProblemDTO{}
	for rows.Next() {
		var problem paymentProblemDTO
		var ticket paymentProblemTicketDTO
		var receivedAt time.Time
		var ticketID, paymentStatus, currency sql.NullString
		var amount sql.NullInt64
		if err := rows.Scan(&problem.ID, &problem.Reason, &receivedAt, &problem.AmountReceivedCents, &problem.Currency,
			&ticketID, &ticket.DisplayName, &paymentStatus, &amount, &currency); err != nil {
			writeError(w, http.StatusInternalServerError, "could not load payment problems")
			return
		}
		problem.ReceivedAt = receivedAt.UTC().Format(time.RFC3339)
		if ticketID.Valid {
			ticket.ID, ticket.PaymentStatus = ticketID.String, paymentStatus.String
			ticket.AmountCents, ticket.Currency = int(amount.Int64), currency.String
			problem.Ticket = &ticket
		}
		problems = append(problems, problem)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not load payment problems")
		return
	}
	writeJSON(w, http.StatusOK, problems)
}
