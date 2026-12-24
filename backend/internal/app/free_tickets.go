package app

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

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

// handleGiveBackTicket cancels a free ticket for its guest, who shows that it is theirs by
// having its code. Repeating it changes nothing.
func (a *App) handleGiveBackTicket(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	ticket, err := a.loadTicketByCode(r.Context(), r.PathValue("code"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "ticket not found")
		return
	}
	if err == nil {
		err = pgx.BeginFunc(r.Context(), a.db, func(tx pgx.Tx) error {
			return a.cancelFreeTicket(r.Context(), tx, ticket.EventID, ticket.ID, "")
		})
	}
	if err == nil {
		ticket, err = a.loadTicketByCode(r.Context(), ticket.Code)
	}
	if err != nil {
		writeCommandError(w, err, "could not give this ticket back")
		return
	}
	writeJSON(w, http.StatusOK, a.ticketDTOFromRow(ticket))
}

// cancelFreeTicket has no actor when the guest does it.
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
	if err := tx.QueryRow(ctx, `
		select e.title, e.status, e.cancelled_at, e.starts_at, e.ends_at, case when `+eventShownSQL+` and e.status = 'published' then e.public_slug end
		from events e where e.id = $1 for share of e
	`, eventID).Scan(&event.Title, &event.Status, &event.CancelledAt, &event.StartsAt, &event.EndsAt, &event.PublicSlug); err != nil {
		return err
	}
	byGuest := actorID == ""
	switch {
	case paymentStatus == "cancelled":
		return nil
	case paymentStatus != "free" && byGuest:
		return refuse(http.StatusConflict, "Only a free ticket can be given back here. Ask the organizer about a refund.")
	case paymentStatus != "free":
		return refuse(http.StatusConflict, "Only a free ticket can be cancelled here. Refund a paid one.")
	case eventStatusIsClosed(event.Status):
		return refuse(http.StatusConflict, "This event has closed, so its tickets no longer change.")
	case event.CancelledAt.Valid:
		return refuse(http.StatusConflict, "This show is cancelled, so nobody can use its tickets.")
	case ticketJourneyIsCheckedIn(status):
		return refuse(http.StatusConflict, "This guest is already checked in.")
	case byGuest && event.Status == eventStatusPublished && event.isOver(a.currentTime()):
		return refuse(http.StatusConflict, "This show is over.")
	}
	if _, err := tx.Exec(ctx, `update tickets set payment_status = 'cancelled' where id = $1`, ticketID); err != nil {
		return err
	}
	title := eventEmailTitle(event)
	action := "ticket.cancelled"
	told := outgoingEmail{
		Recipient: email, Subject: "Your ticket for " + title + " was cancelled", RelatedType: "ticket_cancelled", RelatedID: ticketID,
		Body: "The organizer cancelled your free ticket for " + title + ". It no longer gets you in.\n\n" +
			"This is only about your ticket, and the show is not cancelled. If you think this is a mistake, contact the organizer.",
	}
	if byGuest {
		action = "ticket.given_back"
		again := "contact the organizer."
		if event.PublicSlug.Valid {
			again = "you can get a new ticket while there are places: " + a.publicEventURL(event.PublicSlug.String)
		}
		told.Subject = "You gave back your ticket for " + title
		told.Body = "Your free ticket for " + title + " was given back on its page. It no longer gets you in, and somebody else can have the place.\n\n" +
			"If this was a mistake, or somebody else did it, " + again
	}
	if err := auditTx(ctx, tx, actorID, action, "ticket", ticketID, map[string]any{"eventId": eventID}); err != nil {
		return err
	}
	if email == testTicketEmail {
		return nil
	}
	_, err = a.enqueueEmailTx(ctx, tx, consentPurposeTransactional, told)
	return err
}
