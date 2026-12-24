package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type eventDTO struct {
	EndsAt      *string `json:"endsAt"`
	ID          string  `json:"id"`
	WorkspaceID string  `json:"workspaceId"`
	Title       string  `json:"title"`
	StartsAt    string  `json:"startsAt"`
	// TimeZone is the IANA zone of the place where the show happens. Older events have none.
	TimeZone          *string `json:"timeZone"`
	PublicDescription string  `json:"publicDescription"`
	LocationDisplay   string  `json:"locationDisplay"`
	ImageURL          *string `json:"imageUrl"`
	// CanUploadImage is false on a server that has no place for pictures.
	CanUploadImage   bool   `json:"canUploadImage"`
	TicketAllocation int    `json:"ticketAllocation"`
	PricingMode      string `json:"pricingMode" enum:"free,fixed"`
	TicketPriceCents int    `json:"ticketPriceCents"`
	TicketCurrency   string `json:"ticketCurrency"`
	// RefundNote is what the organizer adds to the rules. RefundPolicy is all that guests read.
	RefundNote             string `json:"refundNote"`
	RefundPolicy           string `json:"refundPolicy"`
	ReservedCount          int    `json:"reservedCount"`
	CheckedInCount         int    `json:"checkedInCount"`
	StaffingOpenCount      int    `json:"staffingOpenCount"`
	StaffingAssignedCount  int    `json:"staffingAssignedCount"`
	StaffingCompletedCount int    `json:"staffingCompletedCount"`
	StaffingCancelledCount int    `json:"staffingCancelledCount"`
	Status                 string `json:"status" enum:"draft,published,postponed,cancelled,end_of_night"`
	// CancelledAt stays set after a cancelled event is closed.
	CancelledAt *string `json:"cancelledAt"`
	PublicSlug  *string `json:"publicSlug"`
	// PublicURL is where guests can open the page. It has none while it is hidden.
	PublicURL *string `json:"publicUrl"`
	// HiddenReason is set while the person who runs the site keeps the public page hidden, or
	// all pages of the workspace.
	HiddenReason *string `json:"hiddenReason"`
}

type eventRow struct {
	EndsAt                 sql.NullTime
	ID                     string
	WorkspaceID            string
	Title                  string
	StartsAt               time.Time
	TimeZone               sql.NullString
	PublicDescription      string
	LocationDisplay        string
	ImageURL               sql.NullString
	TicketAllocation       int
	PricingMode            string
	TicketPriceCents       int
	TicketCurrency         string
	RefundNote             string
	Status                 string
	CancelledAt            sql.NullTime
	MovedFrom              sql.NullTime // Only loadPublicEvent sets this.
	UpdatedAt              time.Time    // Only loadPublicEvent sets this.
	PublicSlug             sql.NullString
	HiddenReason           sql.NullString
	BlockedReason          sql.NullString // Set while the whole workspace is blocked.
	ReservedCount          int
	CheckedInCount         int
	StaffingOpenCount      int
	StaffingAssignedCount  int
	StaffingCompletedCount int
	StaffingCancelledCount int
	CreatedByPersonID      string
	GeneratedAt            sql.NullTime
	GeneratedByEmail       sql.NullString
	ReportID               sql.NullString
	Snapshot               []byte
}

type createEventRequest struct {
	EndsAt            *string `json:"endsAt"`
	Title             string  `json:"title"`
	StartsAt          string  `json:"startsAt"`
	TimeZone          *string `json:"timeZone"`
	PublicDescription string  `json:"publicDescription"`
	LocationDisplay   string  `json:"locationDisplay"`
	ImageURL          string  `json:"imageUrl"`
	TicketAllocation  int     `json:"ticketAllocation"`
	PricingMode       string  `json:"pricingMode"`
	TicketPriceCents  int     `json:"ticketPriceCents"`
	TicketCurrency    string  `json:"ticketCurrency"`
	RefundNote        string  `json:"refundNote"`
}

type updateEventRequest struct {
	EndsAt            *string `json:"endsAt"`
	PollOptionID      *string `json:"pollOptionId"`
	Title             *string `json:"title"`
	StartsAt          *string `json:"startsAt"`
	TimeZone          *string `json:"timeZone"`
	PublicDescription *string `json:"publicDescription"`
	LocationDisplay   *string `json:"locationDisplay"`
	ImageURL          *string `json:"imageUrl"`
	TicketAllocation  *int    `json:"ticketAllocation"`
	PricingMode       *string `json:"pricingMode"`
	TicketPriceCents  *int    `json:"ticketPriceCents"`
	TicketCurrency    *string `json:"ticketCurrency"`
	RefundNote        *string `json:"refundNote"`
	// MoveShifts moves the open shifts by as much as the start moves.
	MoveShifts bool `json:"moveShifts"`
}

func (a *App) handleListEvents(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	workspaceID := r.PathValue("workspaceID")
	if _, ok := a.requirePermission(r, workspaceID, permOperate); !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}

	rows, err := a.db.Query(r.Context(), `
		select e.id, e.workspace_id, e.title, e.starts_at, e.ends_at, e.time_zone, e.public_description, e.location_display, e.image_url,
		       e.ticket_allocation, e.pricing_mode, e.ticket_price_cents, e.ticket_currency, e.refund_note, e.status, e.cancelled_at, e.public_slug, e.hidden_reason,
		       (select blocked_reason from workspaces where id = e.workspace_id) as blocked_reason,
		       (select count(*) from tickets t where t.event_id = e.id and t.payment_status not in ('cancelled', 'refunded')) as reserved_count,
		       (select count(*) from tickets t where t.event_id = e.id and t.status = 'checked_in' and t.payment_status <> 'cancelled') as checked_in_count,
		       coalesce(staffing.staffing_open_count, 0) as staffing_open_count,
		       coalesce(staffing.staffing_assigned_count, 0) as staffing_assigned_count,
		       coalesce(staffing.staffing_completed_count, 0) as staffing_completed_count,
		       coalesce(staffing.staffing_cancelled_count, 0) as staffing_cancelled_count
		from events e
		left join (
			select event_id,
			       count(*) filter (where status = 'open') as staffing_open_count,
			       count(*) filter (where status = 'assigned') as staffing_assigned_count,
			       count(*) filter (where status = 'completed') as staffing_completed_count,
			       count(*) filter (where status = 'cancelled') as staffing_cancelled_count
			from event_staffing_items
			group by event_id
		) staffing on staffing.event_id = e.id
		where e.workspace_id = $1
		order by e.created_at desc, e.title
	`, workspaceID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load events")
		return
	}
	defer rows.Close()

	events := make([]eventDTO, 0)
	for rows.Next() {
		var row eventRow
		if err := rows.Scan(&row.ID, &row.WorkspaceID, &row.Title, &row.StartsAt, &row.EndsAt, &row.TimeZone, &row.PublicDescription, &row.LocationDisplay, &row.ImageURL, &row.TicketAllocation, &row.PricingMode, &row.TicketPriceCents, &row.TicketCurrency, &row.RefundNote, &row.Status, &row.CancelledAt, &row.PublicSlug, &row.HiddenReason, &row.BlockedReason, &row.ReservedCount, &row.CheckedInCount, &row.StaffingOpenCount, &row.StaffingAssignedCount, &row.StaffingCompletedCount, &row.StaffingCancelledCount); err != nil {
			writeError(w, http.StatusInternalServerError, "could not load events")
			return
		}
		events = append(events, a.eventDTOFromRow(row))
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not load events")
		return
	}

	writeJSON(w, http.StatusOK, events)
}

func (a *App) handleCreateEvent(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	workspaceID := r.PathValue("workspaceID")
	actorID, _, ok := a.requireCoordinator(r, workspaceID)
	if !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}

	var req createEventRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	title := strings.TrimSpace(req.Title)
	publicDescription := strings.TrimSpace(req.PublicDescription)
	locationDisplay := strings.TrimSpace(req.LocationDisplay)
	if strings.TrimSpace(req.ImageURL) != "" {
		writeCommandError(w, errPictureAddress, "")
		return
	}
	startsAt, err := parseRFC3339Time(req.StartsAt)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid startsAt")
		return
	}
	endsAt, endErr := parseEventEnd(req.EndsAt, sql.NullTime{}, startsAt)
	if endErr != nil {
		writeError(w, http.StatusBadRequest, endErr.Error())
		return
	}
	timeZone, err := parseEventTimeZone(req.TimeZone, sql.NullString{})
	if err != nil {
		writeCommandError(w, err, "could not check the time zone")
		return
	}
	if title == "" || publicDescription == "" || locationDisplay == "" {
		writeError(w, http.StatusBadRequest, "title, publicDescription, and locationDisplay are required")
		return
	}
	if req.TicketAllocation < 0 {
		writeError(w, http.StatusBadRequest, "ticketAllocation must be non-negative")
		return
	}
	pricingMode, ticketPriceCents, ticketCurrency, err := normalizeEventPricing(req.PricingMode, req.TicketPriceCents, req.TicketCurrency)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	refundNote, err := cleanRefundNote(pricingMode, req.RefundNote)
	if err != nil {
		writeCommandError(w, err, "could not check the refund note")
		return
	}
	paidEvent := pricingMode != "free"
	if paidEvent {
		actorID, ok = a.requirePermission(r, workspaceID, permFinance)
		if !ok {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
		if _, err := a.paidTicketAccount(r.Context(), a.db, workspaceID); err != nil {
			writeCommandError(w, err, "could not check the workspace's payments")
			return
		}
	}

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not start transaction")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()
	if paidEvent {
		if actorID, ok = a.requirePermissionWith(r, tx, workspaceID, permFinance); !ok {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
	}

	var eventID string
	if err := tx.QueryRow(r.Context(), `
		insert into events (workspace_id, title, starts_at, public_description, location_display, ticket_allocation, pricing_mode, ticket_price_cents, ticket_currency, status, created_by_person_id, ends_at, refund_note, time_zone)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'draft', $10, $11, $12, $13)
		returning id
	`, workspaceID, title, startsAt, publicDescription, locationDisplay, req.TicketAllocation, pricingMode, ticketPriceCents, ticketCurrency, actorID, endsAt, refundNote, timeZone).Scan(&eventID); err != nil {
		writeError(w, http.StatusInternalServerError, "could not create event")
		return
	}
	txCtx := context.WithValue(r.Context(), txContextKey{}, tx)
	if err := a.audit(txCtx, actorID, "event.created", "event", eventID, map[string]any{
		"workspaceId":       workspaceID,
		"title":             title,
		"startsAt":          startsAt.UTC().Format(time.RFC3339Nano),
		"timeZone":          nullableString(timeZone),
		"publicDescription": publicDescription,
		"locationDisplay":   locationDisplay,
		"ticketAllocation":  req.TicketAllocation,
		"pricingMode":       pricingMode,
		"ticketPriceCents":  ticketPriceCents,
		"ticketCurrency":    ticketCurrency,
		"refundNote":        refundNote,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "could not record audit")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save event")
		return
	}

	row := eventRow{ID: eventID, WorkspaceID: workspaceID, Title: title, StartsAt: startsAt, EndsAt: endsAt, TimeZone: timeZone, PublicDescription: publicDescription, LocationDisplay: locationDisplay, TicketAllocation: req.TicketAllocation, PricingMode: pricingMode, TicketPriceCents: ticketPriceCents, TicketCurrency: ticketCurrency, RefundNote: refundNote, Status: eventStatusDraft}
	writeJSON(w, http.StatusOK, a.eventDTOFromRow(row))
}

func (a *App) handleGetEvent(w http.ResponseWriter, r *http.Request) {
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
	if _, ok := a.requirePermission(r, event.WorkspaceID, permOperate); !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	writeJSON(w, http.StatusOK, a.eventDTOFromRow(event))
}

func (a *App) handleUpdateEvent(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	// Read the body before locking the event, so a slow request cannot hold
	// the row and a connection.
	var req updateEventRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not start transaction")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()
	event, err := a.lockEvent(r.Context(), tx, r.PathValue("eventID"))
	if err != nil {
		writeCommandError(w, err, "could not load event")
		return
	}
	actorID, role, ok := a.requireRoleWithPermission(r, tx, event.WorkspaceID, permOperate)
	if !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	// Coordinators edit events. Finance keeps setting prices, so a finance
	// member who is not a coordinator may change only the pricing fields
	// (the pricing check below still requires the finance permission).
	coordinator := roleHasPermission(role, permCoordinate)
	if !coordinator && !roleHasPermission(role, permFinance) {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	var chosenPoll string
	if req.PollOptionID != nil {
		if !coordinator {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
		if !event.lifecycle().IsDraft() {
			writeError(w, http.StatusConflict, "an owner can move a published show to another time")
			return
		}
		if req.StartsAt != nil || req.EndsAt != nil {
			writeError(w, http.StatusBadRequest, "choose a poll option without separate times")
			return
		}
		var start time.Time
		var end sql.NullTime
		var zone string
		if !validUUID(*req.PollOptionID) {
			writeError(w, http.StatusBadRequest, "invalid poll option")
			return
		}
		err = tx.QueryRow(r.Context(), `select p.id,o.starts_at,o.ends_at,o.timezone from event_availability_polls p join event_availability_options o on o.poll_id=p.id where p.event_id=$1 and o.id=$2 for update of p`, event.ID, *req.PollOptionID).Scan(&chosenPoll, &start, &end, &zone)
		if err != nil {
			writeError(w, http.StatusNotFound, "poll option not found")
			return
		}
		startValue := start.UTC().Format(time.RFC3339Nano)
		endValue := ""
		if end.Valid {
			endValue = end.Time.UTC().Format(time.RFC3339Nano)
		}
		req.StartsAt = &startValue
		req.EndsAt = &endValue
		if !event.TimeZone.Valid && req.TimeZone == nil {
			req.TimeZone = &zone
		}
	}
	if req.Title == nil && req.StartsAt == nil && req.EndsAt == nil && req.TimeZone == nil && req.PublicDescription == nil && req.LocationDisplay == nil && req.ImageURL == nil && req.TicketAllocation == nil && req.PricingMode == nil && req.TicketPriceCents == nil && req.TicketCurrency == nil && req.RefundNote == nil {
		writeError(w, http.StatusBadRequest, "no changes provided")
		return
	}
	if !coordinator && (req.Title != nil || req.StartsAt != nil || req.EndsAt != nil || req.TimeZone != nil || req.PublicDescription != nil || req.LocationDisplay != nil || req.ImageURL != nil || req.TicketAllocation != nil) {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	before := event.eventRow
	var moving []staffingState
	if req.MoveShifts {
		if moving, err = event.lockMovingStaffing(r.Context()); err != nil {
			writeError(w, http.StatusInternalServerError, "could not load shifts")
			return
		}
	}
	changed, err := event.edit(r.Context(), func(next *eventRow) error {
		if err := applyEventUpdate(next, req); err != nil {
			return err
		}
		return a.checkPricingChange(r.Context(), tx, before, *next)
	})
	if err != nil {
		writeCommandError(w, err, "could not update event")
		return
	}
	if !changed && chosenPoll == "" {
		writeError(w, http.StatusBadRequest, "no changes provided")
		return
	}
	if chosenPoll != "" {
		if _, err := tx.Exec(r.Context(), `update event_availability_polls set status='closed',chosen_option_id=$2 where id=$1`, chosenPoll, *req.PollOptionID); err != nil {
			writeError(w, http.StatusInternalServerError, "could not select poll option")
			return
		}
	}
	permission := permFinance
	if coordinator {
		permission = permCoordinate
	}
	if actorID, ok = a.requirePermissionWith(r, tx, event.WorkspaceID, permission); !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	// An owner demoted to organizer still coordinates, but can no longer
	// commit a change to prices or to what guests are promised about refunds.
	if !samePricing(before, event.eventRow) || before.RefundNote != event.RefundNote {
		if actorID, ok = a.requirePermissionWith(r, tx, event.WorkspaceID, permFinance); !ok {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
	}

	txCtx := context.WithValue(r.Context(), txContextKey{}, tx)
	shiftsMoved := int64(0)
	if by := event.StartsAt.Sub(before.StartsAt); req.MoveShifts && by != 0 {
		if shiftsMoved, err = event.moveStaffing(r.Context(), by); err != nil {
			writeError(w, http.StatusInternalServerError, "could not move shifts")
			return
		}
		for _, item := range moving {
			if err := a.emailStaffingChange(txCtx, tx, item, actorID); err != nil {
				writeError(w, http.StatusInternalServerError, "could not enqueue notification")
				return
			}
		}
	}
	if err := a.audit(txCtx, actorID, "event.updated", "event", event.ID, map[string]any{
		"workspaceId":       event.WorkspaceID,
		"title":             event.Title,
		"startsAt":          event.StartsAt.UTC().Format(time.RFC3339Nano),
		"endsAt":            nullableTimeString(event.EndsAt),
		"timeZone":          nullableString(event.TimeZone),
		"pollOptionId":      req.PollOptionID,
		"publicDescription": event.PublicDescription,
		"locationDisplay":   event.LocationDisplay,
		"imageUrl":          nullableString(event.ImageURL),
		"ticketAllocation":  event.TicketAllocation,
		"pricingMode":       event.PricingMode,
		"ticketPriceCents":  event.TicketPriceCents,
		"ticketCurrency":    event.TicketCurrency,
		"refundNote":        event.RefundNote,
		"shiftsMoved":       shiftsMoved,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "could not record audit")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save event")
		return
	}
	writeJSON(w, http.StatusOK, a.eventDTOFromRow(event.eventRow))
}

// applyEventUpdate copies the requested fields into next. It checks that each
// value is usable; the lifecycle rules are applied by lockedEvent.edit.
func applyEventUpdate(next *eventRow, req updateEventRequest) error {
	if req.Title != nil {
		if next.Title = strings.TrimSpace(*req.Title); next.Title == "" {
			return refuse(http.StatusBadRequest, "title is required")
		}
	}
	if req.PublicDescription != nil {
		if next.PublicDescription = strings.TrimSpace(*req.PublicDescription); next.PublicDescription == "" {
			return refuse(http.StatusBadRequest, "publicDescription is required")
		}
	}
	if req.LocationDisplay != nil {
		if next.LocationDisplay = strings.TrimSpace(*req.LocationDisplay); next.LocationDisplay == "" {
			return refuse(http.StatusBadRequest, "locationDisplay is required")
		}
	}
	if req.ImageURL != nil {
		// An empty address takes the picture off the page.
		value := strings.TrimSpace(*req.ImageURL)
		if value != "" && value != next.ImageURL.String {
			return errPictureAddress
		}
		next.ImageURL = sql.NullString{String: value, Valid: value != ""}
	}
	if req.StartsAt != nil {
		value, err := parseRFC3339Time(*req.StartsAt)
		if err != nil {
			return refuse(http.StatusBadRequest, "invalid startsAt")
		}
		next.StartsAt = value
	}
	endsAt, err := parseEventEnd(req.EndsAt, next.EndsAt, next.StartsAt)
	if err != nil {
		return refuse(http.StatusBadRequest, err.Error())
	}
	next.EndsAt = endsAt
	if next.TimeZone, err = parseEventTimeZone(req.TimeZone, next.TimeZone); err != nil {
		return err
	}
	if req.TicketAllocation != nil {
		if *req.TicketAllocation < 0 {
			return refuse(http.StatusBadRequest, "ticketAllocation must be non-negative")
		}
		next.TicketAllocation = *req.TicketAllocation
	}
	if req.PricingMode != nil || req.TicketPriceCents != nil || req.TicketCurrency != nil {
		mode, priceCents, currency := next.PricingMode, next.TicketPriceCents, next.TicketCurrency
		if req.PricingMode != nil {
			mode = *req.PricingMode
		}
		if req.TicketPriceCents != nil {
			priceCents = *req.TicketPriceCents
		}
		if req.TicketCurrency != nil {
			currency = *req.TicketCurrency
		}
		if next.PricingMode, next.TicketPriceCents, next.TicketCurrency, err = normalizeEventPricing(mode, priceCents, currency); err != nil {
			return refuse(http.StatusBadRequest, err.Error())
		}
	}
	note := next.RefundNote
	if req.RefundNote != nil {
		note = *req.RefundNote
	}
	next.RefundNote, err = cleanRefundNote(next.PricingMode, note)
	return err
}

func (a *App) handlePublishEvent(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not start transaction")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()
	event, err := a.lockEvent(r.Context(), tx, r.PathValue("eventID"))
	if err != nil {
		writeCommandError(w, err, "could not load event")
		return
	}
	actorID, _, ok := a.requireWorkspaceRoleWith(r, tx, event.WorkspaceID, "owner")
	if !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	if event.PricingMode != "free" {
		if _, err := a.paidTicketAccount(r.Context(), tx, event.WorkspaceID); err != nil {
			writeCommandError(w, err, "could not check the workspace's payments")
			return
		}
	}
	if err := event.publish(r.Context()); err != nil {
		writeCommandError(w, err, "could not publish event")
		return
	}
	txCtx := context.WithValue(r.Context(), txContextKey{}, tx)
	if err := a.audit(txCtx, actorID, "event.published", "event", event.ID, map[string]any{
		"workspaceId": event.WorkspaceID,
		"publicSlug":  event.PublicSlug.String,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "could not record audit")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save publication")
		return
	}

	writeJSON(w, http.StatusOK, a.eventDTOFromRow(event.eventRow))
}

func nullableTimeString(value sql.NullTime) *string {
	if !value.Valid {
		return nil
	}
	formatted := value.Time.UTC().Format(time.RFC3339Nano)
	return &formatted
}

func nullableString(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	formatted := value.String
	return &formatted
}

func (a *App) loadEventDetails(ctx context.Context, eventID string) (eventRow, error) {
	var row eventRow
	var id pgtype.UUID
	if eventID == "" || id.Scan(eventID) != nil {
		return row, pgx.ErrNoRows
	}
	err := a.db.QueryRow(ctx, `
		select e.id, e.workspace_id, e.title, e.starts_at, e.ends_at, e.time_zone, e.public_description, e.location_display, e.image_url,
		       e.ticket_allocation, e.pricing_mode, e.ticket_price_cents, e.ticket_currency, e.refund_note, e.status, e.cancelled_at, e.public_slug, e.hidden_reason,
		       (select blocked_reason from workspaces where id = e.workspace_id) as blocked_reason,
		       (select count(*) from tickets t where t.event_id = e.id and t.payment_status not in ('cancelled', 'refunded')) as reserved_count,
		       (select count(*) from tickets t where t.event_id = e.id and t.status = 'checked_in' and t.payment_status <> 'cancelled') as checked_in_count
		from events e
		where e.id = $1
	`, eventID).Scan(&row.ID, &row.WorkspaceID, &row.Title, &row.StartsAt, &row.EndsAt, &row.TimeZone, &row.PublicDescription, &row.LocationDisplay, &row.ImageURL, &row.TicketAllocation, &row.PricingMode, &row.TicketPriceCents, &row.TicketCurrency, &row.RefundNote, &row.Status, &row.CancelledAt, &row.PublicSlug, &row.HiddenReason, &row.BlockedReason, &row.ReservedCount, &row.CheckedInCount)
	if err != nil {
		return eventRow{}, err
	}
	counts, err := a.loadEventStaffingCounts(ctx, row.ID)
	if err != nil {
		return eventRow{}, err
	}
	row.StaffingOpenCount = counts.Open
	row.StaffingAssignedCount = counts.Assigned
	row.StaffingCompletedCount = counts.Completed
	row.StaffingCancelledCount = counts.Cancelled
	return row, nil
}

func (a *App) loadEventDetailsForUpdate(ctx context.Context, tx pgx.Tx, eventID string) (eventRow, error) {
	var row eventRow
	var id pgtype.UUID
	if eventID == "" || id.Scan(eventID) != nil {
		return row, pgx.ErrNoRows
	}
	// The row is locked first and read in a second statement. In a single
	// statement the counts would be from before the wait for the lock.
	if err := tx.QueryRow(ctx, `select e.id from events e where e.id = $1 for update`, eventID).Scan(&row.ID); err != nil {
		return eventRow{}, err
	}
	if err := tx.QueryRow(ctx, `
		select e.id, e.workspace_id, e.title, e.starts_at, e.ends_at, e.time_zone, e.public_description, e.location_display, e.image_url,
		       e.ticket_allocation, e.pricing_mode, e.ticket_price_cents, e.ticket_currency, e.refund_note, e.status, e.cancelled_at, e.public_slug, e.hidden_reason,
		       (select blocked_reason from workspaces where id = e.workspace_id) as blocked_reason,
		       (select count(*) from tickets t where t.event_id = e.id and t.payment_status not in ('cancelled', 'refunded')) as reserved_count,
		       (select count(*) from tickets t where t.event_id = e.id and t.status = 'checked_in' and t.payment_status <> 'cancelled') as checked_in_count,
		       (select count(*) from event_staffing_items esi where esi.event_id = e.id and esi.status = 'open') as staffing_open_count,
		       (select count(*) from event_staffing_items esi where esi.event_id = e.id and esi.status = 'assigned') as staffing_assigned_count,
		       (select count(*) from event_staffing_items esi where esi.event_id = e.id and esi.status = 'completed') as staffing_completed_count,
		       (select count(*) from event_staffing_items esi where esi.event_id = e.id and esi.status = 'cancelled') as staffing_cancelled_count
		from events e
		where e.id = $1
	`, eventID).Scan(&row.ID, &row.WorkspaceID, &row.Title, &row.StartsAt, &row.EndsAt, &row.TimeZone, &row.PublicDescription, &row.LocationDisplay, &row.ImageURL, &row.TicketAllocation, &row.PricingMode, &row.TicketPriceCents, &row.TicketCurrency, &row.RefundNote, &row.Status, &row.CancelledAt, &row.PublicSlug, &row.HiddenReason, &row.BlockedReason, &row.ReservedCount, &row.CheckedInCount, &row.StaffingOpenCount, &row.StaffingAssignedCount, &row.StaffingCompletedCount, &row.StaffingCancelledCount); err != nil {
		return eventRow{}, err
	}
	return row, nil
}

func (a *App) eventDTOFromRow(row eventRow) eventDTO {
	hidden := row.HiddenReason
	if !hidden.Valid {
		hidden = row.BlockedReason
	}
	dto := eventDTO{
		EndsAt:                 nullableTimeString(row.EndsAt),
		ID:                     row.ID,
		WorkspaceID:            row.WorkspaceID,
		Title:                  row.Title,
		StartsAt:               row.StartsAt.UTC().Format(time.RFC3339Nano),
		TimeZone:               nullableString(row.TimeZone),
		PublicDescription:      row.PublicDescription,
		LocationDisplay:        row.LocationDisplay,
		ImageURL:               nullableString(row.ImageURL),
		CanUploadImage:         a.media != nil && a.mediaErr == nil,
		TicketAllocation:       row.TicketAllocation,
		PricingMode:            row.PricingMode,
		TicketPriceCents:       row.TicketPriceCents,
		TicketCurrency:         row.TicketCurrency,
		RefundNote:             row.RefundNote,
		RefundPolicy:           row.refundPolicy(),
		ReservedCount:          row.ReservedCount,
		CheckedInCount:         row.CheckedInCount,
		StaffingOpenCount:      row.StaffingOpenCount,
		StaffingAssignedCount:  row.StaffingAssignedCount,
		StaffingCompletedCount: row.StaffingCompletedCount,
		StaffingCancelledCount: row.StaffingCancelledCount,
		Status:                 row.Status,
		CancelledAt:            nullableTimeString(row.CancelledAt),
		HiddenReason:           nullableString(hidden),
	}
	if row.PublicSlug.Valid {
		slug := row.PublicSlug.String
		dto.PublicSlug = &slug
		if !hidden.Valid {
			url := a.publicEventURL(slug)
			dto.PublicURL = &url
		}
	}
	return dto
}

type eventStaffingCounts struct {
	Open      int
	Assigned  int
	Completed int
	Cancelled int
}

func (a *App) loadEventStaffingCounts(ctx context.Context, eventID string) (eventStaffingCounts, error) {
	var counts eventStaffingCounts
	if err := a.db.QueryRow(ctx, `
		select
			count(*) filter (where status = 'open'),
			count(*) filter (where status = 'assigned'),
			count(*) filter (where status = 'completed'),
			count(*) filter (where status = 'cancelled')
		from event_staffing_items
		where event_id = $1
	`, eventID).Scan(&counts.Open, &counts.Assigned, &counts.Completed, &counts.Cancelled); err != nil {
		return eventStaffingCounts{}, err
	}
	return counts, nil
}

func (a *App) publicEventURL(slug string) string {
	base := strings.TrimRight(strings.TrimSpace(a.config.PublicWebURL), "/")
	if base == "" {
		return "/e/" + slug
	}
	return base + "/e/" + slug
}

func (a *App) publicSlugValue(row eventRow) string {
	if row.PublicSlug.Valid {
		return row.PublicSlug.String
	}
	return ""
}

// parseEventTimeZone returns the requested zone, or the current one when none is requested.
func parseEventTimeZone(requested *string, current sql.NullString) (sql.NullString, error) {
	if requested == nil {
		return current, nil
	}
	name := strings.TrimSpace(*requested)
	if !validTimeZone(name) {
		return current, refuse(http.StatusBadRequest, "timeZone must be a valid IANA time zone")
	}
	return sql.NullString{String: name, Valid: true}, nil
}

func validTimeZone(name string) bool {
	if name == "" || name == "Local" || len(name) > 64 {
		return false
	}
	_, err := time.LoadLocation(name)
	return err == nil
}

// showLocation is the zone to tell the times of a show in: that of the event, or fallback for
// an event without one.
func showLocation(timeZone sql.NullString, fallback *time.Location) *time.Location {
	if zone, err := time.LoadLocation(timeZone.String); timeZone.Valid && err == nil {
		return zone
	}
	return fallback
}

func normalizeEventPricing(pricingMode string, ticketPriceCents int, ticketCurrency string) (string, int, string, error) {
	mode := strings.ToLower(strings.TrimSpace(pricingMode))
	currency := strings.ToLower(strings.TrimSpace(ticketCurrency))
	if mode == "" {
		mode = "free"
	}
	switch mode {
	case "free":
		if ticketPriceCents != 0 {
			return "", 0, "", fmt.Errorf("ticketPriceCents must be 0 for free events")
		}
		return "free", 0, "usd", nil
	case "fixed":
		if ticketPriceCents < 50 {
			return "", 0, "", fmt.Errorf("ticketPriceCents must be at least 50 for fixed events")
		}
		// Stripe refuses a charge that is too large, and a price like that is a typing mistake.
		if ticketPriceCents > 10_000_00 {
			return "", 0, "", errors.New("The ticket price can be at most $10,000.")
		}
		if currency != "usd" {
			return "", 0, "", fmt.Errorf("ticketCurrency must be usd for fixed events")
		}
		return "fixed", ticketPriceCents, "usd", nil
	default:
		return "", 0, "", fmt.Errorf("pricingMode must be free or fixed")
	}
}

func loadPersonEmail(ctx context.Context, q queryRower, personID string) (string, error) {
	var email string
	if err := q.QueryRow(ctx, `select email from people where id = $1`, personID).Scan(&email); err != nil {
		return "", err
	}
	return email, nil
}

func parseRFC3339Time(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, fmt.Errorf("empty time")
	}
	if parsed, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return parsed, nil
	}
	return time.Parse(time.RFC3339, value)
}
