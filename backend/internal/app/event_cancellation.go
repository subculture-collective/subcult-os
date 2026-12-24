package app

import (
	"net/http"

	"github.com/jackc/pgx/v5"
)

// handleCancelEvent calls a published or postponed show off. Sales, role applications, shift claims and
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
		if err := endOpenCheckouts(ctx, tx, event.ID); err != nil {
			return err
		}
		return auditTx(ctx, tx, actorID, "event.cancelled", "event", event.ID, map[string]any{"workspaceId": event.WorkspaceID})
	}); err != nil {
		writeCommandError(w, err, "could not cancel event")
		return
	}
	writeJSON(w, http.StatusOK, a.eventDTOFromRow(event.eventRow))
}
