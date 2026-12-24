package app

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

// handlePostponeEvent takes a published show off its date without giving it a new one.
// Whatever looks for published events stops, as for a cancellation, but tickets stay valid.
// Moving the show ends the postponement. See docs/development/event-lifecycle-changes.md.
func (a *App) handlePostponeEvent(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	ctx := r.Context()
	var event *lockedEvent
	if err := a.runOperatorCommand(r, permCloseEvents, func(tx pgx.Tx) (workspaceID string, err error) {
		if event, err = a.lockEvent(ctx, tx, r.PathValue("eventID")); err != nil {
			return "", err
		}
		return event.WorkspaceID, nil
	}, func(tx pgx.Tx, actorID string) error {
		postponed, err := event.postpone(ctx)
		if err != nil || !postponed {
			return err
		}
		if err := endOpenCheckouts(ctx, tx, event.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			insert into event_moves (event_id, from_starts_at, from_ends_at, shifts_moved, moved_by_person_id) values ($1, $2, $3, 0, $4)
		`, event.ID, event.StartsAt, event.EndsAt, actorID); err != nil {
			return err
		}
		return auditTx(ctx, tx, actorID, "event.postponed", "event", event.ID, map[string]any{
			"workspaceId": event.WorkspaceID,
			"startsAt":    event.StartsAt.UTC().Format(time.RFC3339Nano),
			"endsAt":      nullableTimeString(event.EndsAt),
		})
	}); err != nil {
		writeCommandError(w, err, "could not postpone event")
		return
	}
	writeJSON(w, http.StatusOK, a.eventDTOFromRow(event.eventRow))
}

// postpone takes the event off its date and reports whether it still had one.
func (e *lockedEvent) postpone(ctx context.Context) (bool, error) {
	switch lifecycle := e.lifecycle(); {
	case lifecycle.IsPostponed():
		return false, nil
	case lifecycle.IsCancelled():
		return false, refuse(http.StatusConflict, "event is cancelled")
	case lifecycle.IsClosed():
		return false, refuse(http.StatusConflict, "event is closed")
	case !lifecycle.IsPublished():
		return false, refuse(http.StatusConflict, "event must be published first")
	}
	// Their tickets would not get them in a second time.
	if e.CheckedInCount > 0 {
		return false, refuse(http.StatusConflict, "guests are already checked in, so this show cannot be postponed")
	}
	if _, err := e.tx.Exec(ctx, `update events set status = 'postponed', updated_at = now() where id = $1`, e.ID); err != nil {
		return false, err
	}
	e.Status = eventStatusPostponed
	return true, nil
}

// endOpenCheckouts lets RunCheckoutSettlement end the checkouts of a show that nobody
// should keep paying for.
func endOpenCheckouts(ctx context.Context, tx pgx.Tx, eventID string) error {
	_, err := tx.Exec(ctx, `
		update payment_checkout_attempts a set hold_expires_at = now()
		from tickets t
		where t.id = a.ticket_id and t.event_id = $1 and t.payment_status = 'pending' and a.hold_expires_at > now()
	`, eventID)
	return err
}
