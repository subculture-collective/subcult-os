package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// EventVisibility is what event-hide prints.
type EventVisibility struct {
	ID           string  `json:"id"`
	Title        string  `json:"title"`
	Status       string  `json:"status"`
	HiddenReason *string `json:"hiddenReason"`
	Changed      bool    `json:"changed"`
}

// RunEventHide hides the public page of an event, or shows it again when reason is empty.
// The address is the page's URL, or the last part of it.
func RunEventHide(ctx context.Context, db *pgxpool.Pool, address, reason string) (EventVisibility, error) {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > 500 {
		return EventVisibility{}, errors.New("the reason must be 500 characters or fewer")
	}
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil {
		return EventVisibility{}, errors.New("the event address is not valid")
	}
	a := &App{db: db}
	var result EventVisibility
	err = pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		var eventID string
		err := tx.QueryRow(ctx, `select e.id from events e where `+publicEventAddress, path.Base(parsed.Path)).Scan(&eventID)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("no event has the address %q", address)
		}
		if err != nil {
			return err
		}
		event, err := a.lockEvent(ctx, tx, eventID)
		if err != nil {
			return err
		}
		changed, err := event.setHiddenReason(ctx, reason)
		if err != nil {
			return err
		}
		result = EventVisibility{ID: event.ID, Title: event.Title, Status: event.Status, HiddenReason: nullableString(event.HiddenReason), Changed: changed}
		switch {
		case !changed:
			return nil
		case reason == "":
			return auditTx(ctx, tx, "", "event.shown", "event", event.ID, nil)
		default:
			return auditTx(ctx, tx, "", "event.hidden", "event", event.ID, map[string]any{"reason": reason})
		}
	})
	return result, err
}

// setHiddenReason hides the public page, or shows it again when reason is empty. It reports
// whether anything changed. Nothing else about the event changes.
func (e *lockedEvent) setHiddenReason(ctx context.Context, reason string) (bool, error) {
	next := sql.NullString{String: reason, Valid: reason != ""}
	if next == e.HiddenReason {
		return false, nil
	}
	if _, err := e.tx.Exec(ctx, `update events set hidden_reason = $2, updated_at = now() where id = $1`, e.ID, next); err != nil {
		return false, err
	}
	e.HiddenReason = next
	return true, nil
}
