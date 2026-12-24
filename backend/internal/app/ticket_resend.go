package app

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Limits on sending a guest's tickets again, for each address and event.
const (
	ticketResendInterval = time.Minute
	ticketResendWindow   = 30 * time.Minute
	maxTicketResends     = 5
)

// handleResendTickets emails a guest the tickets they already hold for a public event.
// The answer never says whether the address has one: that would tell anyone who asks
// who is going.
func (a *App) handleResendTickets(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	var req emailRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	email := normalizeEmail(req.Email)
	if !strings.Contains(email, "@") {
		writeError(w, http.StatusBadRequest, "email is required")
		return
	}
	event, err := a.loadPublicEvent(r.Context(), r.PathValue("slug"), true)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "event not found")
		return
	}
	if err == nil {
		err = a.resendTickets(r.Context(), event, email)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not send tickets")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]bool{"ok": true})
}

func (a *App) resendTickets(ctx context.Context, event eventRow, email string) error {
	return pgx.BeginFunc(ctx, a.db, func(tx pgx.Tx) error {
		// The lock makes a second request wait, so that it counts the first one's email.
		rows, err := tx.Query(ctx, `
			select code from tickets
			where event_id = $1 and email = $2 and payment_status in ('free', 'paid')
			order by created_at, id
			for update
		`, event.ID, email)
		if err != nil {
			return err
		}
		codes, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil || len(codes) == 0 {
			return err
		}
		var allowed bool
		if err := tx.QueryRow(ctx, `
			select count(*) < $4 and count(*) filter (where created_at > now() - $5 * interval '1 second') = 0
			from email_outbox
			where related_type = 'ticket_resend' and related_id = $1 and recipient_email = $2
			  and created_at > now() - $3 * interval '1 second'
		`, event.ID, email, ticketResendWindow.Seconds(), maxTicketResends, ticketResendInterval.Seconds()).Scan(&allowed); err != nil || !allowed {
			return err
		}
		title := strings.Join(strings.Fields(event.Title), " ")
		what := "ticket"
		if len(codes) > 1 {
			what = "tickets"
		}
		body := "Your " + what + " for " + title + ":\n"
		for _, code := range codes {
			body += "\n" + a.publicTicketURL(code)
		}
		switch {
		case event.CancelledAt.Valid:
			body += "\n\nThis show is cancelled, so nobody gets in with a ticket. The page shows what happened to any money you paid."
		case event.Status == eventStatusPostponed:
			body += "\n\nThis show is postponed and has no new date yet. The page shows the new date once there is one."
		default:
			body += "\n\n" + strings.TrimSpace(whenAndWhere(event.StartsAt, event.TimeZone, event.LocationDisplay))
		}
		_, err = a.enqueueEmailTx(ctx, tx, consentPurposeTransactional, outgoingEmail{
			Recipient: email, Subject: "Your " + what + " for " + title, RelatedType: "ticket_resend", RelatedID: event.ID,
			Body: body + "\n\nYou get this email because someone asked us to send the " + what + " for this address again. Nothing about your " + what + " has changed.",
		})
		return err
	})
}
