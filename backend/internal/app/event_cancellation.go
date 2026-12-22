package app

import (
	"net/http"

	"github.com/jackc/pgx/v5"
)

// handleCancelEvent calls a published show off. Sales, role applications, shift claims and
// staffing reminders look for published events, so they stop with it. Tickets and payments
// stay as they are: refunds are asked for one by one. See
// docs/development/event-lifecycle-changes.md.
func (a *App) handleCancelEvent(w http.ResponseWriter, r *http.Request) {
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
		cancelled, err := event.cancel(ctx)
		if err != nil || !cancelled {
			return err
		}
		// RunCheckoutSettlement ends these, so nobody keeps paying for a cancelled show.
		if _, err := tx.Exec(ctx, `
			update payment_checkout_attempts a set hold_expires_at = now()
			from tickets t
			where t.id = a.ticket_id and t.event_id = $1 and t.payment_status = 'pending' and a.hold_expires_at > now()
		`, event.ID); err != nil {
			return err
		}
		return auditTx(ctx, tx, actorID, "event.cancelled", "event", event.ID, map[string]any{"workspaceId": event.WorkspaceID})
	}); err != nil {
		writeCommandError(w, err, "could not cancel event")
		return
	}
	writeJSON(w, http.StatusOK, a.eventDTOFromRow(event.eventRow))
}
