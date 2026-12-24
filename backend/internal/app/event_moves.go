package app

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

type moveEventRequest struct {
	StartsAt string `json:"startsAt"`
	// EndsAt is the new end. Without it the show has no end time.
	EndsAt *string `json:"endsAt"`
	// TimeZone is the zone of the place where the show happens now. Without it the zone stays.
	TimeZone *string `json:"timeZone"`
	// MoveShifts moves the open shifts by as much as the start moves.
	MoveShifts bool `json:"moveShifts"`
}

// handleMoveEvent moves a published show to another time, or gives a postponed one its new
// date. Tickets stay valid and nobody is refunded. See
// docs/development/event-lifecycle-changes.md.
func (a *App) handleMoveEvent(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	var req moveEventRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	startsAt, err := parseRFC3339Time(req.StartsAt)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid startsAt")
		return
	}
	endsAt, err := parseEventEnd(req.EndsAt, sql.NullTime{}, startsAt)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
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
		before := event.eventRow
		zone, err := parseEventTimeZone(req.TimeZone, event.TimeZone)
		if err != nil {
			return err
		}
		moved, err := event.move(ctx, a.currentTime(), startsAt, endsAt, zone)
		if err != nil || !moved {
			return err
		}
		shifts := int64(0)
		if req.MoveShifts {
			if shifts, err = event.moveStaffing(ctx, event.StartsAt.Sub(before.StartsAt)); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `
			insert into event_moves (event_id, from_starts_at, from_ends_at, to_starts_at, to_ends_at, shifts_moved, moved_by_person_id)
			values ($1, $2, $3, $4, $5, $6, $7)
		`, event.ID, before.StartsAt, before.EndsAt, event.StartsAt, event.EndsAt, shifts, actorID); err != nil {
			return err
		}
		return auditTx(ctx, tx, actorID, "event.moved", "event", event.ID, map[string]any{
			"workspaceId":  event.WorkspaceID,
			"fromStartsAt": before.StartsAt.UTC().Format(time.RFC3339Nano),
			"fromEndsAt":   nullableTimeString(before.EndsAt),
			"startsAt":     event.StartsAt.UTC().Format(time.RFC3339Nano),
			"endsAt":       nullableTimeString(event.EndsAt),
			"fromTimeZone": nullableString(before.TimeZone),
			"timeZone":     nullableString(event.TimeZone),
			"shiftsMoved":  shifts,
			"wasPostponed": before.Status == eventStatusPostponed,
		})
	}); err != nil {
		writeCommandError(w, err, "could not move event")
		return
	}
	writeJSON(w, http.StatusOK, a.eventDTOFromRow(event.eventRow))
}

// move changes the time of a published show and reports whether it was another time. A
// postponed show is published again, also when it returns to the time it had.
func (e *lockedEvent) move(ctx context.Context, now, startsAt time.Time, endsAt sql.NullTime, zone sql.NullString) (bool, error) {
	lifecycle := e.lifecycle()
	switch {
	case lifecycle.IsCancelled():
		return false, refuse(http.StatusConflict, "event is cancelled")
	case lifecycle.IsClosed():
		return false, refuse(http.StatusConflict, "event is closed")
	case !lifecycle.IsPublished() && !lifecycle.IsPostponed():
		return false, refuse(http.StatusConflict, "event must be published first")
	}
	if !lifecycle.IsPostponed() && startsAt.Equal(e.StartsAt) && sameNullTime(endsAt, e.EndsAt) && zone == e.TimeZone {
		return false, nil
	}
	if !startsAt.After(now) {
		return false, refuse(http.StatusBadRequest, "the new start must be in the future")
	}
	// Their tickets would not get them in a second time.
	if e.CheckedInCount > 0 {
		return false, refuse(http.StatusConflict, "guests are already checked in, so this show cannot move")
	}
	if _, err := e.tx.Exec(ctx, `update events set status = 'published', starts_at = $2, ends_at = $3, time_zone = $4, updated_at = now() where id = $1`, e.ID, startsAt, endsAt, zone); err != nil {
		return false, err
	}
	e.Status, e.StartsAt, e.EndsAt, e.TimeZone = eventStatusPublished, startsAt, endsAt, zone
	return true, nil
}

// movingStaffingSQL picks the items that move with their show. Completed and cancelled ones keep
// their times.
const movingStaffingSQL = `event_id = $1 and status in ('open', 'assigned') and (starts_at is not null or ends_at is not null)`

// lockMovingStaffing locks the items that moveStaffing moves and reads who holds a place on them.
func (e *lockedEvent) lockMovingStaffing(ctx context.Context) ([]staffingState, error) {
	rows, err := e.tx.Query(ctx, `select id::text from event_staffing_items where `+movingStaffingSQL+` order by id for update`, e.ID)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	items := make([]staffingState, len(ids))
	for i, id := range ids {
		if items[i], err = loadStaffingState(ctx, e.tx, id); err != nil {
			return nil, err
		}
	}
	return items, nil
}

// moveStaffing moves the open shifts and tasks by as much as the start of the show moved, and
// returns how many.
func (e *lockedEvent) moveStaffing(ctx context.Context, by time.Duration) (int64, error) {
	if by == 0 {
		return 0, nil
	}
	// Seconds, not a number of days: a shift keeps its distance to the start of the show when the
	// clocks change in between.
	tag, err := e.tx.Exec(ctx, `
		update event_staffing_items
		set starts_at = starts_at + make_interval(secs => $2), ends_at = ends_at + make_interval(secs => $2), updated_at = now()
		where `+movingStaffingSQL, e.ID, by.Seconds())
	return tag.RowsAffected(), err
}

// movedFromSQL is the start that event e had at the given time, or null when it starts then now.
func movedFromSQL(at string) string {
	return `nullif((select m.from_starts_at from event_moves m where m.event_id = e.id and m.moved_at > ` + at + ` order by m.moved_at limit 1), e.starts_at)`
}
