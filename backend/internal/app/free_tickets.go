package app

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// freeTicketDTO is a free ticket that still gets somebody in, for the people who run the event.
type freeTicketDTO struct {
	ID          string  `json:"id"`
	DisplayName *string `json:"displayName"`
	Email       string  `json:"email"`
	CheckedInAt *string `json:"checkedInAt"`
}

func (a *App) handleListFreeTickets(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	var tickets []freeTicketDTO
	if err := a.runOperatorCommand(r, permCoordinate, ofEvent(r), func(tx pgx.Tx, _ string) error {
		rows, err := tx.Query(r.Context(), `
			select id, display_name, email, checked_in_at from tickets
			where event_id = $1 and payment_status = 'free'
			order by lower(coalesce(nullif(display_name, ''), email)), id
		`, r.PathValue("eventID"))
		if err != nil {
			return err
		}
		tickets, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (ticket freeTicketDTO, err error) {
			var checkedInAt sql.NullTime
			err = row.Scan(&ticket.ID, &ticket.DisplayName, &ticket.Email, &checkedInAt)
			ticket.CheckedInAt = nullableTimeString(checkedInAt)
			return ticket, err
		})
		return err
	}); err != nil {
		writeCommandError(w, err, "could not load free tickets")
		return
	}
	writeJSON(w, http.StatusOK, tickets)
}

// handleCancelFreeTicket takes a free ticket back and tells its guest. Repeating it changes nothing.
func (a *App) handleCancelFreeTicket(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	if err := a.runOperatorCommand(r, permCoordinate, ofEvent(r), func(tx pgx.Tx, actorID string) error {
		return a.cancelFreeTicket(r.Context(), tx, r.PathValue("eventID"), r.PathValue("ticketID"), actorID)
	}); err != nil {
		writeCommandError(w, err, "could not cancel this ticket")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) cancelFreeTicket(ctx context.Context, tx pgx.Tx, eventID, ticketID, actorID string) error {
	if _, err := uuid.Parse(ticketID); err != nil {
		return refuse(http.StatusNotFound, "ticket not found")
	}
	var email, paymentStatus, status string
	err := tx.QueryRow(ctx, `select email, payment_status, status from tickets where id = $1 and event_id = $2 for update`, ticketID, eventID).Scan(&email, &paymentStatus, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return refuse(http.StatusNotFound, "ticket not found")
	}
	if err != nil {
		return err
	}
	// After the ticket, as at the door.
	var event eventRow
	if err := tx.QueryRow(ctx, `select title, status, cancelled_at from events where id = $1 for share`, eventID).
		Scan(&event.Title, &event.Status, &event.CancelledAt); err != nil {
		return err
	}
	switch {
	case paymentStatus == "cancelled":
		return nil
	case paymentStatus != "free":
		return refuse(http.StatusConflict, "Only a free ticket can be cancelled here. Refund a paid one.")
	case eventStatusIsClosed(event.Status):
		return refuse(http.StatusConflict, "This event has closed, so its tickets no longer change.")
	case event.CancelledAt.Valid:
		return refuse(http.StatusConflict, "This show is cancelled, so nobody can use its tickets.")
	case ticketJourneyIsCheckedIn(status):
		return refuse(http.StatusConflict, "This guest is already checked in.")
	}
	if _, err := tx.Exec(ctx, `update tickets set payment_status = 'cancelled' where id = $1`, ticketID); err != nil {
		return err
	}
	if err := auditTx(ctx, tx, actorID, "ticket.cancelled", "ticket", ticketID, map[string]any{"eventId": eventID}); err != nil {
		return err
	}
	if email == testTicketEmail {
		return nil
	}
	title := strings.Join(strings.Fields(event.Title), " ")
	_, err = a.enqueueEmailTx(ctx, tx, consentPurposeTransactional, outgoingEmail{
		Recipient: email, Subject: "Your ticket for " + title + " was cancelled", RelatedType: "ticket_cancelled", RelatedID: ticketID,
		Body: "The organizer cancelled your free ticket for " + title + ". It no longer gets you in.\n\n" +
			"This is only about your ticket, and the show is not cancelled. If you think this is a mistake, contact the organizer.",
	})
	return err
}
