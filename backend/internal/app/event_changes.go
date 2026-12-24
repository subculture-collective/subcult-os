package app

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
)

// lockedEvent is an event row locked by the caller's transaction. Every write
// to an existing events row goes through its methods, which apply the rules in
// event_lifecycle.go to the locked row. A request that waited for the lock
// therefore sees what the request before it left behind.
type lockedEvent struct {
	eventRow
	tx pgx.Tx
}

func (a *App) lockEvent(ctx context.Context, tx pgx.Tx, eventID string) (*lockedEvent, error) {
	row, err := a.loadEventDetailsForUpdate(ctx, tx, eventID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, refuse(http.StatusNotFound, "event not found")
	}
	if err != nil {
		return nil, err
	}
	return &lockedEvent{eventRow: row, tx: tx}, nil
}

func (e *lockedEvent) lifecycle() eventLifecycle { return lifecycleFromEventRow(e.eventRow) }

// publish makes a draft public and closes its open availability polls.
func (e *lockedEvent) publish(ctx context.Context) error {
	if lifecycle := e.lifecycle(); !lifecycle.CanPublish() {
		switch {
		case lifecycle.IsClosed():
			return refuse(http.StatusConflict, "event is closed")
		case lifecycle.IsCancelled():
			return refuse(http.StatusConflict, "event is cancelled")
		case lifecycle.IsPostponed():
			return refuse(http.StatusConflict, "event is postponed; an owner can set its new date")
		case !lifecycle.IsDraft():
			return refuse(http.StatusConflict, "event is already published")
		case !lifecycle.ReadyToPublish():
			return refuse(http.StatusBadRequest, "The show needs a title, a description, a location and a start time before you publish.")
		default:
			return refuse(http.StatusBadRequest, "Enter how many tickets there are before you publish.")
		}
	}
	if err := e.tx.QueryRow(ctx, `
		update events
		set status = 'published',
		    public_slug = coalesce(public_slug, event_public_slug(id, title)),
		    published_at = coalesce(published_at, now()),
		    updated_at = now()
		where id = $1
		returning public_slug
	`, e.ID).Scan(&e.PublicSlug); err != nil {
		return err
	}
	if _, err := e.tx.Exec(ctx, `update event_availability_polls set status='closed' where event_id=$1 and status='open'`, e.ID); err != nil {
		return err
	}
	e.Status = eventStatusPublished
	return nil
}

// cancel calls the event off and reports whether it was still on.
func (e *lockedEvent) cancel(ctx context.Context) (bool, error) {
	switch lifecycle := e.lifecycle(); {
	case lifecycle.IsCancelled():
		return false, nil
	case lifecycle.IsClosed():
		return false, refuse(http.StatusConflict, "event is closed")
	case !lifecycle.IsPublished() && !lifecycle.IsPostponed():
		return false, refuse(http.StatusConflict, "event must be published first")
	}
	if err := e.tx.QueryRow(ctx, `
		update events set status = 'cancelled', cancelled_at = now(), updated_at = now()
		where id = $1
		returning cancelled_at
	`, e.ID).Scan(&e.CancelledAt); err != nil {
		return false, err
	}
	e.Status = eventStatusCancelled
	return true, nil
}

// close ends the event and reports whether it was still open.
func (e *lockedEvent) close(ctx context.Context) (bool, error) {
	lifecycle := e.lifecycle()
	if lifecycle.IsPostponed() {
		return false, refuse(http.StatusConflict, "event is postponed; set its new date or cancel it first")
	}
	if !lifecycle.CanEndOfNight() {
		return false, refuse(http.StatusConflict, "event must be published first")
	}
	if lifecycle.IsClosed() {
		return false, nil
	}
	if _, err := e.tx.Exec(ctx, `
		update events
		set status = 'end_of_night', ended_at = coalesce(ended_at, now()), updated_at = now()
		where id = $1
	`, e.ID); err != nil {
		return false, err
	}
	e.Status = eventStatusEndOfNight
	return true, nil
}

// edit lets change fill in a copy of the row, checks the result against the
// rules and saves it. It reports whether anything changed. An error from change
// is returned as it is.
func (e *lockedEvent) edit(ctx context.Context, change func(next *eventRow) error) (bool, error) {
	lifecycle := e.lifecycle()
	if !lifecycle.CanEdit() {
		return false, refuse(http.StatusConflict, "event is closed")
	}
	next := e.eventRow
	if err := change(&next); err != nil {
		return false, err
	}
	endsAtChanged := !sameNullTime(next.EndsAt, e.EndsAt)
	// The first zone only says where a show is that has a time already.
	zoneChanged := next.TimeZone != e.TimeZone && e.TimeZone.Valid
	switch {
	case !lifecycle.CanChangeTitle(next.Title):
		return false, refuse(http.StatusConflict, "title cannot change after publish")
	case lifecycle.IsPostponed() && !lifecycle.CanChangeStartsAt(next.StartsAt):
		return false, refuse(http.StatusConflict, "event is postponed; an owner can set its new date")
	case !lifecycle.CanChangeStartsAt(next.StartsAt):
		return false, refuse(http.StatusConflict, "Someone already has a ticket, so only an owner can give the show another time.")
	case (endsAtChanged || zoneChanged) && !lifecycle.IsDraft():
		return false, refuse(http.StatusConflict, "an owner can move a published show to another time")
	case !lifecycle.CanChangeTicketAllocation(next.TicketAllocation):
		return false, refuse(http.StatusConflict, "ticket allocation cannot go below reserved tickets")
	case !lifecycle.CanChangePricing(next.PricingMode, next.TicketPriceCents, next.TicketCurrency):
		return false, refuse(http.StatusConflict, "pricing cannot change after tickets exist")
	}
	if next.Title == e.Title && next.StartsAt.Equal(e.StartsAt) && !endsAtChanged && next.TimeZone == e.TimeZone &&
		next.PublicDescription == e.PublicDescription && next.LocationDisplay == e.LocationDisplay &&
		next.ImageURL == e.ImageURL && next.TicketAllocation == e.TicketAllocation && samePricing(next, e.eventRow) && next.RefundNote == e.RefundNote {
		return false, nil
	}
	if _, err := e.tx.Exec(ctx, `
		update events
		set title = $2,
		    starts_at = $3,
		    ends_at = $4,
		    public_description = $5,
		    location_display = $6,
		    image_url = $7,
		    ticket_allocation = $8,
		    pricing_mode = $9,
		    ticket_price_cents = $10,
		    ticket_currency = $11,
		    refund_note = $12,
		    time_zone = $13,
		    updated_at = now()
		where id = $1
	`, e.ID, next.Title, next.StartsAt, next.EndsAt, next.PublicDescription, next.LocationDisplay, next.ImageURL,
		next.TicketAllocation, next.PricingMode, next.TicketPriceCents, next.TicketCurrency, next.RefundNote, next.TimeZone); err != nil {
		return false, err
	}
	e.eventRow = next
	return true, nil
}

func samePricing(a, b eventRow) bool {
	return a.PricingMode == b.PricingMode && a.TicketPriceCents == b.TicketPriceCents && a.TicketCurrency == b.TicketCurrency
}
