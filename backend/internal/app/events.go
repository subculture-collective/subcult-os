package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type eventDTO struct {
	EndsAt                 *string `json:"endsAt"`
	ID                     string  `json:"id"`
	WorkspaceID            string  `json:"workspaceId"`
	Title                  string  `json:"title"`
	StartsAt               string  `json:"startsAt"`
	PublicDescription      string  `json:"publicDescription"`
	LocationDisplay        string  `json:"locationDisplay"`
	ImageURL               *string `json:"imageUrl"`
	TicketAllocation       int     `json:"ticketAllocation"`
	PricingMode            string  `json:"pricingMode" enum:"free,fixed"`
	TicketPriceCents       int     `json:"ticketPriceCents"`
	TicketCurrency         string  `json:"ticketCurrency"`
	ReservedCount          int     `json:"reservedCount"`
	CheckedInCount         int     `json:"checkedInCount"`
	StaffingOpenCount      int     `json:"staffingOpenCount"`
	StaffingAssignedCount  int     `json:"staffingAssignedCount"`
	StaffingCompletedCount int     `json:"staffingCompletedCount"`
	StaffingCancelledCount int     `json:"staffingCancelledCount"`
	Status                 string  `json:"status" enum:"draft,published,end_of_night"`
	PublicSlug             *string `json:"publicSlug"`
	PublicURL              *string `json:"publicUrl"`
}

type eventReportDTO struct {
	DoorLinks              []doorLinkCheckIns         `json:"doorLinks,omitempty"`
	ID                     string                     `json:"id"`
	EventID                string                     `json:"eventId"`
	Title                  string                     `json:"title"`
	StartsAt               string                     `json:"startsAt"`
	PublicURL              string                     `json:"publicUrl"`
	TicketAllocation       int                        `json:"ticketAllocation"`
	TicketsReserved        int                        `json:"ticketsReserved"`
	TicketsCheckedIn       int                        `json:"ticketsCheckedIn"`
	NoShows                int                        `json:"noShows"`
	SettlementSummary      *eventSettlementSummaryDTO `json:"settlementSummary,omitempty"`
	GeneratedAt            string                     `json:"generatedAt"`
	GeneratedByMemberEmail string                     `json:"generatedByMemberEmail"`
}

type eventArchiveDTO struct {
	ID            string                        `json:"id"`
	EventID       string                        `json:"eventId"`
	ReportID      string                        `json:"reportId"`
	SettlementID  string                        `json:"settlementId"`
	SeededEventID *string                       `json:"seededEventId,omitempty"`
	Status        string                        `json:"status"`
	NoteCount     int                           `json:"noteCount"`
	Participants  []eventArchiveParticipantDTO  `json:"participants"`
	StaffingItems []eventArchiveStaffingItemDTO `json:"staffingItems"`
	Notes         []eventArchiveNoteDTO         `json:"notes"`
	CreatedAt     string                        `json:"createdAt"`
	UpdatedAt     string                        `json:"updatedAt"`
}

type eventArchiveParticipantDTO struct {
	ID                  string `json:"id"`
	ArchiveID           string `json:"archiveId"`
	SourceApplicationID string `json:"sourceApplicationId"`
	RoleName            string `json:"roleName"`
	ParticipantName     string `json:"participantName"`
	Status              string `json:"status"`
	CreatedAt           string `json:"createdAt"`
}

type eventArchiveStaffingItemDTO struct {
	ID                   string  `json:"id"`
	ArchiveID            string  `json:"archiveId"`
	SourceStaffingItemID string  `json:"sourceStaffingItemId"`
	Title                string  `json:"title"`
	Kind                 string  `json:"kind"`
	Status               string  `json:"status"`
	AssigneeName         *string `json:"assigneeName,omitempty"`
	CreatedAt            string  `json:"createdAt"`
}

type eventArchiveNoteDTO struct {
	ID                string `json:"id"`
	ArchiveID         string `json:"archiveId"`
	Body              string `json:"body"`
	CreatedByPersonID string `json:"createdByPersonId"`
	CreatedAt         string `json:"createdAt"`
}

type eventSettlementSummaryDTO struct {
	Currency              string `json:"currency"`
	GrossPaidRevenueCents int    `json:"grossPaidRevenueCents"`
	PaidTicketCount       int    `json:"paidTicketCount"`
	PendingTicketCount    int    `json:"pendingTicketCount"`
	CancelledTicketCount  int    `json:"cancelledTicketCount"`
	FreeTicketCount       int    `json:"freeTicketCount"`
	ReservedCount         int    `json:"reservedCount"`
}

type createSettlementAdjustmentRequest struct {
	AmountCents int    `json:"amountCents"`
	Label       string `json:"label"`
	Reason      string `json:"reason"`
}

type createArchiveNoteRequest struct {
	Body string `json:"body"`
}

type eventSettlementAdjustmentDTO struct {
	ID                string `json:"id"`
	SettlementID      string `json:"settlementId"`
	AmountCents       int    `json:"amountCents"`
	Label             string `json:"label"`
	Reason            string `json:"reason"`
	CreatedByPersonID string `json:"createdByPersonId"`
	CreatedAt         string `json:"createdAt"`
}

type eventSettlementDTO struct {
	ID                    string                         `json:"id"`
	EventID               string                         `json:"eventId"`
	Currency              string                         `json:"currency"`
	GrossPaidRevenueCents int                            `json:"grossPaidRevenueCents"`
	PaidTicketCount       int                            `json:"paidTicketCount"`
	PendingTicketCount    int                            `json:"pendingTicketCount"`
	CancelledTicketCount  int                            `json:"cancelledTicketCount"`
	FreeTicketCount       int                            `json:"freeTicketCount"`
	ReservedCount         int                            `json:"reservedCount"`
	AdjustmentTotalCents  int                            `json:"adjustmentTotalCents"`
	NetTotalCents         int                            `json:"netTotalCents"`
	Status                string                         `json:"status"`
	GeneratedAt           string                         `json:"generatedAt"`
	FinalizedAt           *string                        `json:"finalizedAt,omitempty"`
	FinalizedByPersonID   *string                        `json:"finalizedByPersonId,omitempty"`
	Adjustments           []eventSettlementAdjustmentDTO `json:"adjustments"`
}

func (a *App) ensureEventArchive(ctx context.Context, tx pgx.Tx, eventID, reportID, actorID string) (string, bool, error) {
	var settlementID string
	if err := tx.QueryRow(ctx, `
		select id
		from event_settlements
		where event_id = $1
	`, eventID).Scan(&settlementID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", false, nil
		}
		return "", false, err
	}
	tag, err := tx.Exec(ctx, `
		insert into event_archives (event_id, report_id, settlement_id, created_by_person_id)
		values ($1, $2, $3, $4)
		on conflict (event_id) do nothing
	`, eventID, reportID, settlementID, actorID)
	if err != nil {
		return "", false, err
	}
	created := tag.RowsAffected() > 0
	var archiveID string
	if err := tx.QueryRow(ctx, `
		select id
		from event_archives
		where event_id = $1
	`, eventID).Scan(&archiveID); err != nil {
		return "", false, err
	}
	return archiveID, created, nil
}

func (a *App) snapshotArchiveParticipants(ctx context.Context, tx pgx.Tx, eventID, archiveID string) error {
	if archiveID == "" {
		return nil
	}
	_, err := tx.Exec(ctx, `
		insert into event_archive_participants (archive_id, source_application_id, role_name, participant_name, status)
		select $1, a.id, r.name, a.applicant_name, a.status
		from event_role_applications a
		join event_roles r on r.id = a.role_id and r.event_id = a.event_id
		where a.event_id = $2
		  and a.status in ('accepted', 'confirmed')
		order by r.name asc, a.applicant_name asc, a.id asc
		on conflict (archive_id, source_application_id) do nothing
	`, archiveID, eventID)
	return err
}

func (a *App) snapshotArchiveStaffingItems(ctx context.Context, tx pgx.Tx, eventID, archiveID string) error {
	if archiveID == "" {
		return nil
	}
	_, err := tx.Exec(ctx, `
		insert into event_archive_staffing_items (
			archive_id, source_staffing_item_id, title, kind, status, assignee_name
		)
		select $1, esi.id, esi.title, esi.kind, esi.status,
		       coalesce(nullif(trim(p.display_name), ''), p.email, era.applicant_name)
		from event_staffing_items esi
		left join people p on p.id = esi.assigned_person_id
		left join event_role_applications era on era.id = esi.assigned_application_id
		where esi.event_id = $2
		  and esi.status <> 'cancelled'
		order by case esi.status
			when 'open' then 0
			when 'assigned' then 1
			when 'completed' then 2
			else 3
		end, esi.title asc, esi.id asc
		on conflict (archive_id, source_staffing_item_id) do nothing
	`, archiveID, eventID)
	return err
}

type eventSettlementRow struct {
	ID                    string
	EventID               string
	Currency              string
	GrossPaidRevenueCents int
	PaidTicketCount       int
	PendingTicketCount    int
	CancelledTicketCount  int
	FreeTicketCount       int
	ReservedCount         int
	Status                string
	GeneratedAt           time.Time
	FinalizedAt           sql.NullTime
	FinalizedByPersonID   sql.NullString
}

type eventSettlementAdjustmentRow struct {
	ID                string
	SettlementID      string
	AmountCents       int
	Label             string
	Reason            string
	CreatedByPersonID string
	CreatedAt         time.Time
}

type eventRow struct {
	EndsAt                 sql.NullTime
	ID                     string
	WorkspaceID            string
	Title                  string
	StartsAt               time.Time
	PublicDescription      string
	LocationDisplay        string
	ImageURL               sql.NullString
	TicketAllocation       int
	PricingMode            string
	TicketPriceCents       int
	TicketCurrency         string
	Status                 string
	PublicSlug             sql.NullString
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
	PublicDescription string  `json:"publicDescription"`
	LocationDisplay   string  `json:"locationDisplay"`
	ImageURL          string  `json:"imageUrl"`
	TicketAllocation  int     `json:"ticketAllocation"`
	PricingMode       string  `json:"pricingMode"`
	TicketPriceCents  int     `json:"ticketPriceCents"`
	TicketCurrency    string  `json:"ticketCurrency"`
}

type updateEventRequest struct {
	EndsAt            *string `json:"endsAt"`
	PollOptionID      *string `json:"pollOptionId"`
	Title             *string `json:"title"`
	StartsAt          *string `json:"startsAt"`
	PublicDescription *string `json:"publicDescription"`
	LocationDisplay   *string `json:"locationDisplay"`
	ImageURL          *string `json:"imageUrl"`
	TicketAllocation  *int    `json:"ticketAllocation"`
	PricingMode       *string `json:"pricingMode"`
	TicketPriceCents  *int    `json:"ticketPriceCents"`
	TicketCurrency    *string `json:"ticketCurrency"`
}

func (a *App) handleListEvents(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	workspaceID := r.PathValue("workspaceID")
	if _, _, ok := a.requireWorkspaceRole(r, workspaceID, "owner", "member"); !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}

	rows, err := a.db.Query(r.Context(), `
		select e.id, e.workspace_id, e.title, e.starts_at, e.ends_at, e.public_description, e.location_display, e.image_url,
		       e.ticket_allocation, e.pricing_mode, e.ticket_price_cents, e.ticket_currency, e.status, e.public_slug,
		       (select count(*) from tickets t where t.event_id = e.id and t.payment_status <> 'cancelled') as reserved_count,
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
		if err := rows.Scan(&row.ID, &row.WorkspaceID, &row.Title, &row.StartsAt, &row.EndsAt, &row.PublicDescription, &row.LocationDisplay, &row.ImageURL, &row.TicketAllocation, &row.PricingMode, &row.TicketPriceCents, &row.TicketCurrency, &row.Status, &row.PublicSlug, &row.ReservedCount, &row.CheckedInCount, &row.StaffingOpenCount, &row.StaffingAssignedCount, &row.StaffingCompletedCount, &row.StaffingCancelledCount); err != nil {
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
	imageURL := strings.TrimSpace(req.ImageURL)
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
	paidEvent := pricingMode != "free"
	if paidEvent {
		actorID, ok = a.requirePermission(r, workspaceID, permFinance)
		if !ok {
			writeError(w, http.StatusForbidden, "forbidden")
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
		insert into events (workspace_id, title, starts_at, public_description, location_display, image_url, ticket_allocation, pricing_mode, ticket_price_cents, ticket_currency, status, created_by_person_id, ends_at)
		values ($1, $2, $3, $4, $5, nullif($6, ''), $7, $8, $9, $10, 'draft', $11, $12)
		returning id
	`, workspaceID, title, startsAt, publicDescription, locationDisplay, imageURL, req.TicketAllocation, pricingMode, ticketPriceCents, ticketCurrency, actorID, endsAt).Scan(&eventID); err != nil {
		writeError(w, http.StatusInternalServerError, "could not create event")
		return
	}
	txCtx := context.WithValue(r.Context(), txContextKey{}, tx)
	if err := a.audit(txCtx, actorID, "event.created", "event", eventID, map[string]any{
		"workspaceId":       workspaceID,
		"title":             title,
		"startsAt":          startsAt.UTC().Format(time.RFC3339Nano),
		"publicDescription": publicDescription,
		"locationDisplay":   locationDisplay,
		"imageUrl":          imageURL,
		"ticketAllocation":  req.TicketAllocation,
		"pricingMode":       pricingMode,
		"ticketPriceCents":  ticketPriceCents,
		"ticketCurrency":    ticketCurrency,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "could not record audit")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save event")
		return
	}

	row := eventRow{ID: eventID, WorkspaceID: workspaceID, Title: title, StartsAt: startsAt, EndsAt: endsAt, PublicDescription: publicDescription, LocationDisplay: locationDisplay, ImageURL: sql.NullString{String: imageURL, Valid: imageURL != ""}, TicketAllocation: req.TicketAllocation, PricingMode: pricingMode, TicketPriceCents: ticketPriceCents, TicketCurrency: ticketCurrency, Status: eventStatusDraft}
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
	if _, _, ok := a.requireWorkspaceRole(r, event.WorkspaceID, "owner", "member"); !ok {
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
	event, err := a.loadEventDetailsForUpdate(r.Context(), tx, r.PathValue("eventID"))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "event not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not load event")
		return
	}
	actorID, role, ok := a.requireWorkspaceRoleWith(r, tx, event.WorkspaceID, "owner", "member")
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
	event.ReservedCount, err = loadReservedTicketCount(r.Context(), tx, event.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load ticket capacity")
		return
	}
	lifecycle := lifecycleFromEventRow(event)

	var chosenPoll string
	if req.PollOptionID != nil {
		if !coordinator {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
		if event.Status != eventStatusDraft {
			writeError(w, http.StatusConflict, "use the lifecycle/reschedule flow for a published event")
			return
		}
		if req.StartsAt != nil || req.EndsAt != nil {
			writeError(w, http.StatusBadRequest, "choose a poll option without separate times")
			return
		}
		var start time.Time
		var end sql.NullTime
		if !validUUID(*req.PollOptionID) {
			writeError(w, http.StatusBadRequest, "invalid poll option")
			return
		}
		err = tx.QueryRow(r.Context(), `select p.id,o.starts_at,o.ends_at from event_availability_polls p join event_availability_options o on o.poll_id=p.id where p.event_id=$1 and o.id=$2 for update of p`, event.ID, *req.PollOptionID).Scan(&chosenPoll, &start, &end)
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
	}
	if req.Title == nil && req.StartsAt == nil && req.EndsAt == nil && req.PublicDescription == nil && req.LocationDisplay == nil && req.ImageURL == nil && req.TicketAllocation == nil && req.PricingMode == nil && req.TicketPriceCents == nil && req.TicketCurrency == nil {
		writeError(w, http.StatusBadRequest, "no changes provided")
		return
	}
	if !coordinator && (req.Title != nil || req.StartsAt != nil || req.EndsAt != nil || req.PublicDescription != nil || req.LocationDisplay != nil || req.ImageURL != nil || req.TicketAllocation != nil) {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	if !lifecycle.CanEdit() {
		writeError(w, http.StatusConflict, "event is closed")
		return
	}

	newTitle := event.Title
	newStartsAt := event.StartsAt
	newPublicDescription := event.PublicDescription
	newLocationDisplay := event.LocationDisplay
	newImageURL := event.ImageURL
	newTicketAllocation := event.TicketAllocation
	newPricingMode := event.PricingMode
	newTicketPriceCents := event.TicketPriceCents
	newTicketCurrency := event.TicketCurrency
	changed := chosenPoll != ""
	pricingChanged := false

	if req.Title != nil {
		title := strings.TrimSpace(*req.Title)
		if title == "" {
			writeError(w, http.StatusBadRequest, "title is required")
			return
		}
		if !lifecycle.CanChangeTitle(title) {
			writeError(w, http.StatusConflict, "title cannot change after publish")
			return
		}
		if title != event.Title {
			newTitle = title
			changed = true
		}
	}
	if req.PublicDescription != nil {
		value := strings.TrimSpace(*req.PublicDescription)
		if value == "" {
			writeError(w, http.StatusBadRequest, "publicDescription is required")
			return
		}
		if value != event.PublicDescription {
			newPublicDescription = value
			changed = true
		}
	}
	if req.LocationDisplay != nil {
		value := strings.TrimSpace(*req.LocationDisplay)
		if value == "" {
			writeError(w, http.StatusBadRequest, "locationDisplay is required")
			return
		}
		if value != event.LocationDisplay {
			newLocationDisplay = value
			changed = true
		}
	}
	if req.ImageURL != nil {
		value := strings.TrimSpace(*req.ImageURL)
		if value != event.ImageURL.String || (value == "") == event.ImageURL.Valid {
			newImageURL = sql.NullString{String: value, Valid: value != ""}
			changed = true
		}
	}
	if req.StartsAt != nil {
		value, parseErr := parseRFC3339Time(*req.StartsAt)
		if parseErr != nil {
			writeError(w, http.StatusBadRequest, "invalid startsAt")
			return
		}
		if !lifecycle.CanChangeStartsAt(value) {
			writeError(w, http.StatusConflict, "cannot change startsAt after reservations exist")
			return
		}
		if !value.Equal(event.StartsAt) {
			newStartsAt = value
			changed = true
		}
	}
	newEndsAt, endErr := parseEventEnd(req.EndsAt, event.EndsAt, newStartsAt)
	if endErr != nil {
		writeError(w, http.StatusBadRequest, endErr.Error())
		return
	}
	if newEndsAt.Valid != event.EndsAt.Valid || !newEndsAt.Time.Equal(event.EndsAt.Time) {
		if event.Status != eventStatusDraft {
			writeError(w, http.StatusConflict, "use the lifecycle/reschedule flow for a published event")
			return
		}
		changed = true
	}
	if req.TicketAllocation != nil {
		if *req.TicketAllocation < 0 {
			writeError(w, http.StatusBadRequest, "ticketAllocation must be non-negative")
			return
		}
		if !lifecycle.CanChangeTicketAllocation(*req.TicketAllocation) {
			writeError(w, http.StatusConflict, "ticket allocation cannot go below reserved tickets")
			return
		}
		if *req.TicketAllocation != event.TicketAllocation {
			newTicketAllocation = *req.TicketAllocation
			changed = true
		}
	}
	if req.PricingMode != nil || req.TicketPriceCents != nil || req.TicketCurrency != nil {
		candidateMode := event.PricingMode
		candidatePriceCents := event.TicketPriceCents
		candidateCurrency := event.TicketCurrency
		if req.PricingMode != nil {
			candidateMode = *req.PricingMode
		}
		if req.TicketPriceCents != nil {
			candidatePriceCents = *req.TicketPriceCents
		}
		if req.TicketCurrency != nil {
			candidateCurrency = *req.TicketCurrency
		}
		normalizedMode, normalizedPriceCents, normalizedCurrency, pricingErr := normalizeEventPricing(candidateMode, candidatePriceCents, candidateCurrency)
		if pricingErr != nil {
			writeError(w, http.StatusBadRequest, pricingErr.Error())
			return
		}
		if normalizedMode != event.PricingMode || normalizedPriceCents != event.TicketPriceCents || normalizedCurrency != event.TicketCurrency {
			if !lifecycle.CanChangePricing(normalizedMode, normalizedPriceCents, normalizedCurrency) {
				writeError(w, http.StatusConflict, "pricing cannot change after tickets exist")
				return
			}
			newPricingMode = normalizedMode
			newTicketPriceCents = normalizedPriceCents
			newTicketCurrency = normalizedCurrency
			pricingChanged = true
			changed = true
		}
	}
	if !changed {
		writeError(w, http.StatusBadRequest, "no changes provided")
		return
	}
	if pricingChanged {
		if actorID, ok = a.requirePermissionWith(r, tx, event.WorkspaceID, permFinance); !ok {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
	}
	if err := tx.QueryRow(r.Context(), `
		update events
		set title = $2,
		    starts_at = $3,
		    ends_at = $12,
		    public_description = $4,
		    location_display = $5,
		    image_url = $6,
		    ticket_allocation = $7,
		    pricing_mode = case when $11 then $8 else pricing_mode end,
		    ticket_price_cents = case when $11 then $9 else ticket_price_cents end,
		    ticket_currency = case when $11 then $10 else ticket_currency end,
		    updated_at = now()
		where id = $1
		returning pricing_mode, ticket_price_cents, ticket_currency
	`, event.ID, newTitle, newStartsAt, newPublicDescription, newLocationDisplay, newImageURL, newTicketAllocation, newPricingMode, newTicketPriceCents, newTicketCurrency, pricingChanged, newEndsAt).Scan(&newPricingMode, &newTicketPriceCents, &newTicketCurrency); err != nil {
		writeError(w, http.StatusInternalServerError, "could not update event")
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
	// commit a pricing change. Recheck that permission after the UPDATE.
	if pricingChanged {
		if actorID, ok = a.requirePermissionWith(r, tx, event.WorkspaceID, permFinance); !ok {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
	}

	txCtx := context.WithValue(r.Context(), txContextKey{}, tx)
	if err := a.audit(txCtx, actorID, "event.updated", "event", event.ID, map[string]any{
		"workspaceId":       event.WorkspaceID,
		"title":             newTitle,
		"startsAt":          newStartsAt.UTC().Format(time.RFC3339Nano),
		"endsAt":            nullableTimeString(newEndsAt),
		"pollOptionId":      req.PollOptionID,
		"publicDescription": newPublicDescription,
		"locationDisplay":   newLocationDisplay,
		"imageUrl":          nullableString(newImageURL),
		"ticketAllocation":  newTicketAllocation,
		"pricingMode":       newPricingMode,
		"ticketPriceCents":  newTicketPriceCents,
		"ticketCurrency":    newTicketCurrency,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "could not record audit")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save event")
		return
	}

	event.Title = newTitle
	event.StartsAt = newStartsAt
	event.EndsAt = newEndsAt
	event.PublicDescription = newPublicDescription
	event.LocationDisplay = newLocationDisplay
	event.ImageURL = newImageURL
	event.TicketAllocation = newTicketAllocation
	event.PricingMode = newPricingMode
	event.TicketPriceCents = newTicketPriceCents
	event.TicketCurrency = newTicketCurrency
	writeJSON(w, http.StatusOK, a.eventDTOFromRow(event))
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
	// The rules below must hold for the row being written, so lock it first: a
	// close or another publish may have finished while this request waited.
	event, err := a.loadEventDetailsForUpdate(r.Context(), tx, r.PathValue("eventID"))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "event not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not load event")
		return
	}
	actorID, _, ok := a.requireWorkspaceRoleWith(r, tx, event.WorkspaceID, "owner")
	if !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	lifecycle := lifecycleFromEventRow(event)
	if lifecycle.IsClosed() {
		writeError(w, http.StatusConflict, "event is closed")
		return
	}
	if !lifecycle.IsDraft() {
		writeError(w, http.StatusConflict, "event is already published")
		return
	}
	if !lifecycle.ReadyToPublish() {
		writeError(w, http.StatusBadRequest, "event is incomplete")
		return
	}
	if !lifecycle.HasPublishableTicketAllocation() {
		writeError(w, http.StatusBadRequest, "ticketAllocation must be greater than zero")
		return
	}

	slug := event.ID
	if err := tx.QueryRow(r.Context(), `
		update events
		set status = 'published',
		    public_slug = coalesce(public_slug, $2),
		    published_at = coalesce(published_at, now()),
		    updated_at = now()
		where id = $1
		returning public_slug
	`, event.ID, slug).Scan(&slug); err != nil {
		writeError(w, http.StatusInternalServerError, "could not publish event")
		return
	}
	if _, err := tx.Exec(r.Context(), `update event_availability_polls set status='closed' where event_id=$1 and status='open'`, event.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "could not close event polls")
		return
	}
	txCtx := context.WithValue(r.Context(), txContextKey{}, tx)
	if err := a.audit(txCtx, actorID, "event.published", "event", event.ID, map[string]any{
		"workspaceId": event.WorkspaceID,
		"publicSlug":  slug,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "could not record audit")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save publication")
		return
	}

	event.Status = eventStatusPublished
	event.PublicSlug = sql.NullString{String: slug, Valid: true}
	writeJSON(w, http.StatusOK, a.eventDTOFromRow(event))
}

func (a *App) handleEndOfNight(w http.ResponseWriter, r *http.Request) {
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
	actorID, _, ok := a.requireWorkspaceRole(r, event.WorkspaceID, "owner")
	if !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	lifecycle := lifecycleFromEventRow(event)
	if !lifecycle.CanEndOfNight() {
		writeError(w, http.StatusConflict, "event must be published first")
		return
	}

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not start transaction")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	if err := tx.QueryRow(r.Context(), `
		select status
		from events
		where id = $1
		for update
	`, event.ID).Scan(&event.Status); err != nil {
		writeError(w, http.StatusInternalServerError, "could not lock event")
		return
	}

	var existingSnapshot []byte
	var existingReportID string
	var existingGeneratedAt time.Time
	var existingGeneratedBy string
	err = tx.QueryRow(r.Context(), `
		select id, generated_at, snapshot
		from event_reports
		where event_id = $1
	`, event.ID).Scan(&existingReportID, &existingGeneratedAt, &existingSnapshot)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusInternalServerError, "could not load report")
		return
	}
	if err == nil {
		if !eventStatusIsClosed(event.Status) {
			if _, err := tx.Exec(r.Context(), `
				update events
				set status = 'end_of_night', ended_at = coalesce(ended_at, now()), updated_at = now()
				where id = $1
			`, event.ID); err != nil {
				writeError(w, http.StatusInternalServerError, "could not close event")
				return
			}
			txCtx := context.WithValue(r.Context(), txContextKey{}, tx)
			if err := a.audit(txCtx, actorID, "event.end_of_night", "event", event.ID, map[string]any{
				"workspaceId": event.WorkspaceID,
				"reportId":    existingReportID,
			}); err != nil {
				writeError(w, http.StatusInternalServerError, "could not record audit")
				return
			}
		}
		archiveID, created, err := a.ensureEventArchive(r.Context(), tx, event.ID, existingReportID, actorID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not create archive")
			return
		}
		if created {
			if err := a.snapshotArchiveParticipants(r.Context(), tx, event.ID, archiveID); err != nil {
				writeError(w, http.StatusInternalServerError, "could not create archive participants")
				return
			}
			if err := a.snapshotArchiveStaffingItems(r.Context(), tx, event.ID, archiveID); err != nil {
				writeError(w, http.StatusInternalServerError, "could not create archive staffing")
				return
			}
		}
		if err := tx.Commit(r.Context()); err != nil {
			writeError(w, http.StatusInternalServerError, "could not save report")
			return
		}
		var report eventReportDTO
		if err := json.Unmarshal(existingSnapshot, &report); err != nil {
			writeError(w, http.StatusInternalServerError, "could not decode report")
			return
		}
		_ = existingGeneratedAt
		_ = existingGeneratedBy
		writeJSON(w, http.StatusOK, report)
		return
	}

	if !eventStatusIsPublished(event.Status) {
		writeError(w, http.StatusConflict, "event is not published")
		return
	}

	actorEmail, err := a.loadPersonEmail(r.Context(), actorID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load actor")
		return
	}
	generatedAt := time.Now().UTC()
	var grossPaidRevenueCents int64
	var paidTicketCount int64
	var pendingTicketCount int64
	var cancelledTicketCount int64
	var freeTicketCount int64
	var reservedCount int64
	var checkedInCount int64
	if err := tx.QueryRow(r.Context(), `
		select
			coalesce(sum(case when payment_status = 'paid' then amount_cents else 0 end), 0),
			count(*) filter (where payment_status = 'paid'),
			count(*) filter (where payment_status = 'pending'),
			count(*) filter (where payment_status = 'cancelled'),
			count(*) filter (where payment_status = 'free'),
			count(*) filter (where payment_status <> 'cancelled'),
			count(*) filter (where status = 'checked_in' and payment_status <> 'cancelled')
		from tickets
		where event_id = $1
	`, event.ID).Scan(&grossPaidRevenueCents, &paidTicketCount, &pendingTicketCount, &cancelledTicketCount, &freeTicketCount, &reservedCount, &checkedInCount); err != nil {
		writeError(w, http.StatusInternalServerError, "could not load report summary")
		return
	}
	if pendingTicketCount > 0 {
		writeError(w, http.StatusConflict, "pending paid tickets must settle or expire before end of night")
		return
	}
	report := settlementReportFromCounts(a.publicEventURL(a.publicSlugValue(event)), event, settlementTicketCounts{
		GrossPaidRevenueCents: grossPaidRevenueCents,
		PaidTicketCount:       paidTicketCount,
		PendingTicketCount:    pendingTicketCount,
		CancelledTicketCount:  cancelledTicketCount,
		FreeTicketCount:       freeTicketCount,
		ReservedCount:         reservedCount,
		CheckedInCount:        checkedInCount,
	}, generatedAt, actorEmail)
	report.DoorLinks, err = loadDoorLinkCheckIns(r.Context(), tx, event.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load door link counts")
		return
	}
	payload, err := json.Marshal(report)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not encode report")
		return
	}
	if err := tx.QueryRow(r.Context(), `
		insert into event_reports (event_id, generated_by_person_id, snapshot)
		values ($1, $2, $3)
		returning id
	`, event.ID, actorID, payload).Scan(&report.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "could not store report")
		return
	}
	if payload, err = json.Marshal(report); err != nil {
		writeError(w, http.StatusInternalServerError, "could not encode report")
		return
	}
	if _, err := tx.Exec(r.Context(), `
		update event_reports
		set snapshot = $2
		where id = $1
	`, report.ID, payload); err != nil {
		writeError(w, http.StatusInternalServerError, "could not store report")
		return
	}
	if _, err := tx.Exec(r.Context(), `
		insert into event_settlements (
			event_id, currency, gross_paid_revenue_cents, paid_ticket_count, pending_ticket_count,
			cancelled_ticket_count, free_ticket_count, reserved_count, status, generated_at, generated_by_person_id
		)
		values ($1, $2, $3, $4, $5, $6, $7, $8, 'open', $9, $10)
		on conflict (event_id) do nothing
	`, event.ID, report.SettlementSummary.Currency, report.SettlementSummary.GrossPaidRevenueCents, report.SettlementSummary.PaidTicketCount, report.SettlementSummary.PendingTicketCount, report.SettlementSummary.CancelledTicketCount, report.SettlementSummary.FreeTicketCount, report.SettlementSummary.ReservedCount, generatedAt, actorID); err != nil {
		writeError(w, http.StatusInternalServerError, "could not store settlement")
		return
	}
	archiveID, created, err := a.ensureEventArchive(r.Context(), tx, event.ID, report.ID, actorID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create archive")
		return
	}
	if created {
		if err := a.snapshotArchiveParticipants(r.Context(), tx, event.ID, archiveID); err != nil {
			writeError(w, http.StatusInternalServerError, "could not create archive participants")
			return
		}
		if err := a.snapshotArchiveStaffingItems(r.Context(), tx, event.ID, archiveID); err != nil {
			writeError(w, http.StatusInternalServerError, "could not create archive staffing")
			return
		}
	}
	if _, err := tx.Exec(r.Context(), `
		update events
		set status = 'end_of_night', ended_at = coalesce(ended_at, now()), updated_at = now()
		where id = $1
	`, event.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "could not close event")
		return
	}
	txCtx := context.WithValue(r.Context(), txContextKey{}, tx)
	if err := a.audit(txCtx, actorID, "event.end_of_night", "event", event.ID, map[string]any{
		"workspaceId":      event.WorkspaceID,
		"reportId":         report.ID,
		"ticketsReserved":  event.ReservedCount,
		"ticketsCheckedIn": event.CheckedInCount,
		"noShows":          report.NoShows,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "could not record audit")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save report")
		return
	}

	writeJSON(w, http.StatusOK, report)
}

func (a *App) handleGetReport(w http.ResponseWriter, r *http.Request) {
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
	if _, ok := a.requirePermission(r, event.WorkspaceID, permFinance); !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}

	var snapshot []byte
	if err := a.db.QueryRow(r.Context(), `
		select snapshot
		from event_reports
		where event_id = $1
	`, event.ID).Scan(&snapshot); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "report not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not load report")
		return
	}
	var report eventReportDTO
	if err := json.Unmarshal(snapshot, &report); err != nil {
		writeError(w, http.StatusInternalServerError, "could not decode report")
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (a *App) handleGetSettlement(w http.ResponseWriter, r *http.Request) {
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
	if _, ok := a.requirePermission(r, event.WorkspaceID, permFinance); !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}

	settlement, err := a.loadSettlementDTO(r.Context(), event.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "settlement not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not load settlement")
		return
	}

	writeJSON(w, http.StatusOK, settlement)
}

func (a *App) handleGetArchive(w http.ResponseWriter, r *http.Request) {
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
	if _, _, ok := a.requireCoordinator(r, event.WorkspaceID); !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}

	archive, err := a.loadArchiveDTO(r.Context(), event.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "archive not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not load archive")
		return
	}

	writeJSON(w, http.StatusOK, archive)
}

func (a *App) handleCreateArchiveNote(w http.ResponseWriter, r *http.Request) {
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
	actorID, _, ok := a.requireWorkspaceRole(r, event.WorkspaceID, "owner")
	if !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}

	var req createArchiveNoteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	body := strings.TrimSpace(req.Body)
	if body == "" {
		writeError(w, http.StatusBadRequest, "note body is required")
		return
	}

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not start transaction")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	var archiveID string
	var reportID string
	var settlementID string
	var status string
	var noteCount int
	if err := tx.QueryRow(r.Context(), `
		select id, report_id, settlement_id, status, note_count
		from event_archives
		where event_id = $1
		for update
	`, event.ID).Scan(&archiveID, &reportID, &settlementID, &status, &noteCount); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "archive not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not load archive")
		return
	}

	var noteID string
	if err := tx.QueryRow(r.Context(), `
		insert into event_archive_notes (archive_id, body, created_by_person_id)
		values ($1, $2, $3)
		returning id
	`, archiveID, body, actorID).Scan(&noteID); err != nil {
		writeError(w, http.StatusInternalServerError, "could not create archive note")
		return
	}
	if _, err := tx.Exec(r.Context(), `
		update event_archives
		set note_count = note_count + 1, updated_at = now()
		where id = $1
	`, archiveID); err != nil {
		writeError(w, http.StatusInternalServerError, "could not update archive")
		return
	}
	txCtx := context.WithValue(r.Context(), txContextKey{}, tx)
	if err := a.audit(txCtx, actorID, "archive.note_created", "event_archive", archiveID, map[string]any{
		"eventId":           event.ID,
		"noteId":            noteID,
		"body":              body,
		"createdByPersonId": actorID,
		"reportId":          reportID,
		"settlementId":      settlementID,
		"status":            status,
		"noteCount":         noteCount + 1,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "could not record audit")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save archive note")
		return
	}

	archive, err := a.loadArchiveDTO(r.Context(), event.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load archive")
		return
	}
	writeJSON(w, http.StatusOK, archive)
}

func (a *App) handleSeedDraftFromArchive(w http.ResponseWriter, r *http.Request) {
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
	actorID, _, ok := a.requireWorkspaceRole(r, event.WorkspaceID, "owner")
	if !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not start transaction")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	var archiveID string
	var seededEventID sql.NullString
	if err := tx.QueryRow(r.Context(), `
		select id, seeded_event_id
		from event_archives
		where event_id = $1
		for update
	`, event.ID).Scan(&archiveID, &seededEventID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "archive not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not load archive")
		return
	}
	if seededEventID.Valid {
		var seeded eventRow
		if err := tx.QueryRow(r.Context(), `
			select id, workspace_id, title, starts_at, ends_at, public_description, location_display,
			       ticket_allocation, pricing_mode, ticket_price_cents, ticket_currency,
			       status, public_slug, created_by_person_id
			from events
			where id = $1
		`, seededEventID.String).Scan(
			&seeded.ID,
			&seeded.WorkspaceID,
			&seeded.Title,
			&seeded.StartsAt,
			&seeded.EndsAt,
			&seeded.PublicDescription,
			&seeded.LocationDisplay,
			&seeded.TicketAllocation,
			&seeded.PricingMode,
			&seeded.TicketPriceCents,
			&seeded.TicketCurrency,
			&seeded.Status,
			&seeded.PublicSlug,
			&seeded.CreatedByPersonID,
		); err != nil {
			writeError(w, http.StatusInternalServerError, "could not load draft")
			return
		}
		seeded.ReservedCount = 0
		seeded.CheckedInCount = 0
		if err := tx.Commit(r.Context()); err != nil {
			writeError(w, http.StatusInternalServerError, "could not save draft")
			return
		}
		writeJSON(w, http.StatusOK, a.eventDTOFromRow(seeded))
		return
	}

	seededStartsAt := event.StartsAt.AddDate(0, 0, 7)
	var seeded eventRow
	if err := tx.QueryRow(r.Context(), `
		insert into events (
			workspace_id, title, starts_at, public_description, location_display,
			ticket_allocation, pricing_mode, ticket_price_cents, ticket_currency,
			status, created_by_person_id
		)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'draft', $10)
		returning id, workspace_id, title, starts_at, ends_at, public_description, location_display,
		          ticket_allocation, pricing_mode, ticket_price_cents, ticket_currency,
		          status, public_slug, created_by_person_id
	`, event.WorkspaceID, event.Title, seededStartsAt, event.PublicDescription, event.LocationDisplay, event.TicketAllocation, event.PricingMode, event.TicketPriceCents, event.TicketCurrency, actorID).Scan(
		&seeded.ID,
		&seeded.WorkspaceID,
		&seeded.Title,
		&seeded.StartsAt,
		&seeded.EndsAt,
		&seeded.PublicDescription,
		&seeded.LocationDisplay,
		&seeded.TicketAllocation,
		&seeded.PricingMode,
		&seeded.TicketPriceCents,
		&seeded.TicketCurrency,
		&seeded.Status,
		&seeded.PublicSlug,
		&seeded.CreatedByPersonID,
	); err != nil {
		writeError(w, http.StatusInternalServerError, "could not create draft")
		return
	}
	seeded.ReservedCount = 0
	seeded.CheckedInCount = 0
	if _, err := tx.Exec(r.Context(), `
		update event_archives
		set seeded_event_id = $2, updated_at = now()
		where id = $1
	`, archiveID, seeded.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "could not link draft")
		return
	}
	txCtx := context.WithValue(r.Context(), txContextKey{}, tx)
	if err := a.audit(txCtx, actorID, "archive.seed_draft_created", "event_archive", archiveID, map[string]any{
		"eventId":        event.ID,
		"newEventId":     seeded.ID,
		"workspaceId":    event.WorkspaceID,
		"sourceStartsAt": event.StartsAt.UTC().Format(time.RFC3339Nano),
		"startsAt":       seededStartsAt.UTC().Format(time.RFC3339Nano),
		"title":          event.Title,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "could not record audit")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save draft")
		return
	}

	writeJSON(w, http.StatusOK, a.eventDTOFromRow(seeded))
}

func (a *App) handleCreateSettlementAdjustment(w http.ResponseWriter, r *http.Request) {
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
	actorID, ok := a.requirePermission(r, event.WorkspaceID, permFinance)
	if !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}

	var req createSettlementAdjustmentRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	label := strings.TrimSpace(req.Label)
	reason := strings.TrimSpace(req.Reason)
	if req.AmountCents == 0 {
		writeError(w, http.StatusBadRequest, "amountCents must be non-zero")
		return
	}
	if label == "" {
		writeError(w, http.StatusBadRequest, "label is required")
		return
	}

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not start transaction")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	var settlementRow eventSettlementRow
	if err := tx.QueryRow(r.Context(), `
		select id, event_id, currency, gross_paid_revenue_cents, paid_ticket_count,
		       pending_ticket_count, cancelled_ticket_count, free_ticket_count, reserved_count,
		       status, generated_at, finalized_at, finalized_by_person_id
		from event_settlements
		where event_id = $1
		for update
	`, event.ID).Scan(&settlementRow.ID, &settlementRow.EventID, &settlementRow.Currency, &settlementRow.GrossPaidRevenueCents, &settlementRow.PaidTicketCount, &settlementRow.PendingTicketCount, &settlementRow.CancelledTicketCount, &settlementRow.FreeTicketCount, &settlementRow.ReservedCount, &settlementRow.Status, &settlementRow.GeneratedAt, &settlementRow.FinalizedAt, &settlementRow.FinalizedByPersonID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "settlement not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not load settlement")
		return
	}
	if actorID, ok = a.requirePermissionWith(r, tx, event.WorkspaceID, permFinance); !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	if settlementRow.Status != "open" {
		writeError(w, http.StatusConflict, "settlement is not open")
		return
	}

	var adjustmentID string
	if err := tx.QueryRow(r.Context(), `
		insert into event_settlement_adjustments (settlement_id, amount_cents, label, reason, created_by_person_id)
		values ($1, $2, $3, $4, $5)
		returning id
	`, settlementRow.ID, req.AmountCents, label, reason, actorID).Scan(&adjustmentID); err != nil {
		writeError(w, http.StatusInternalServerError, "could not create adjustment")
		return
	}
	txCtx := context.WithValue(r.Context(), txContextKey{}, tx)
	if err := a.audit(txCtx, actorID, "settlement.adjustment_created", "event_settlement_adjustment", adjustmentID, map[string]any{
		"eventId":           event.ID,
		"settlementId":      settlementRow.ID,
		"amountCents":       req.AmountCents,
		"label":             label,
		"reason":            reason,
		"createdByPersonId": actorID,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "could not record audit")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save adjustment")
		return
	}

	settlement, err := a.loadSettlementDTO(r.Context(), event.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load settlement")
		return
	}
	writeJSON(w, http.StatusOK, settlement)
}

func (a *App) handleFinalizeSettlement(w http.ResponseWriter, r *http.Request) {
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
	actorID, ok := a.requirePermission(r, event.WorkspaceID, permFinance)
	if !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not start transaction")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	var settlementRow eventSettlementRow
	if err := tx.QueryRow(r.Context(), `
		select id, event_id, currency, gross_paid_revenue_cents, paid_ticket_count,
		       pending_ticket_count, cancelled_ticket_count, free_ticket_count, reserved_count,
		       status, generated_at, finalized_at, finalized_by_person_id
		from event_settlements
		where event_id = $1
		for update
	`, event.ID).Scan(&settlementRow.ID, &settlementRow.EventID, &settlementRow.Currency, &settlementRow.GrossPaidRevenueCents, &settlementRow.PaidTicketCount, &settlementRow.PendingTicketCount, &settlementRow.CancelledTicketCount, &settlementRow.FreeTicketCount, &settlementRow.ReservedCount, &settlementRow.Status, &settlementRow.GeneratedAt, &settlementRow.FinalizedAt, &settlementRow.FinalizedByPersonID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "settlement not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not load settlement")
		return
	}
	if actorID, ok = a.requirePermissionWith(r, tx, event.WorkspaceID, permFinance); !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}

	if settlementRow.Status != "open" && settlementRow.Status != "finalized" {
		writeError(w, http.StatusConflict, "settlement is not open")
		return
	}

	if settlementRow.Status == "open" {
		if _, err := tx.Exec(r.Context(), `
			update event_settlements
			set status = 'finalized', finalized_at = now(), finalized_by_person_id = $2, updated_at = now()
			where id = $1
		`, settlementRow.ID, actorID); err != nil {
			writeError(w, http.StatusInternalServerError, "could not finalize settlement")
			return
		}
		settledTxCtx := context.WithValue(r.Context(), txContextKey{}, tx)
		if err := a.audit(settledTxCtx, actorID, "settlement.finalized", "event_settlement", settlementRow.ID, map[string]any{
			"eventId": event.ID,
		}); err != nil {
			writeError(w, http.StatusInternalServerError, "could not record audit")
			return
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save settlement")
		return
	}

	settlement, err := a.loadSettlementDTO(r.Context(), event.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load settlement")
		return
	}
	writeJSON(w, http.StatusOK, settlement)
}

func (a *App) loadSettlementDTO(ctx context.Context, eventID string) (eventSettlementDTO, error) {
	var row eventSettlementRow
	if err := a.db.QueryRow(ctx, `
		select id, event_id, currency, gross_paid_revenue_cents, paid_ticket_count,
		       pending_ticket_count, cancelled_ticket_count, free_ticket_count, reserved_count,
		       status, generated_at, finalized_at, finalized_by_person_id
		from event_settlements
		where event_id = $1
	`, eventID).Scan(&row.ID, &row.EventID, &row.Currency, &row.GrossPaidRevenueCents, &row.PaidTicketCount, &row.PendingTicketCount, &row.CancelledTicketCount, &row.FreeTicketCount, &row.ReservedCount, &row.Status, &row.GeneratedAt, &row.FinalizedAt, &row.FinalizedByPersonID); err != nil {
		return eventSettlementDTO{}, err
	}

	rows, err := a.db.Query(ctx, `
		select id, settlement_id, amount_cents, label, reason, created_by_person_id, created_at
		from event_settlement_adjustments
		where settlement_id = $1
		order by created_at asc, id asc
	`, row.ID)
	if err != nil {
		return eventSettlementDTO{}, err
	}
	defer rows.Close()

	adjustments := make([]eventSettlementAdjustmentDTO, 0)
	for rows.Next() {
		var adjustment eventSettlementAdjustmentRow
		if err := rows.Scan(&adjustment.ID, &adjustment.SettlementID, &adjustment.AmountCents, &adjustment.Label, &adjustment.Reason, &adjustment.CreatedByPersonID, &adjustment.CreatedAt); err != nil {
			return eventSettlementDTO{}, err
		}
		adjustments = append(adjustments, eventSettlementAdjustmentDTO{
			ID:                adjustment.ID,
			SettlementID:      adjustment.SettlementID,
			AmountCents:       adjustment.AmountCents,
			Label:             adjustment.Label,
			Reason:            adjustment.Reason,
			CreatedByPersonID: adjustment.CreatedByPersonID,
			CreatedAt:         adjustment.CreatedAt.UTC().Format(time.RFC3339Nano),
		})
	}
	if err := rows.Err(); err != nil {
		return eventSettlementDTO{}, err
	}
	adjustmentTotalCents := settlementAdjustmentTotalCents(adjustments)

	return eventSettlementDTO{
		ID:                    row.ID,
		EventID:               row.EventID,
		Currency:              row.Currency,
		GrossPaidRevenueCents: row.GrossPaidRevenueCents,
		PaidTicketCount:       row.PaidTicketCount,
		PendingTicketCount:    row.PendingTicketCount,
		CancelledTicketCount:  row.CancelledTicketCount,
		FreeTicketCount:       row.FreeTicketCount,
		ReservedCount:         row.ReservedCount,
		AdjustmentTotalCents:  adjustmentTotalCents,
		NetTotalCents:         settlementNetTotalCents(row.GrossPaidRevenueCents, adjustmentTotalCents),
		Status:                row.Status,
		GeneratedAt:           row.GeneratedAt.UTC().Format(time.RFC3339Nano),
		FinalizedAt:           nullableTimeString(row.FinalizedAt),
		FinalizedByPersonID:   nullableString(row.FinalizedByPersonID),
		Adjustments:           adjustments,
	}, nil
}

func (a *App) loadArchiveDTO(ctx context.Context, eventID string) (eventArchiveDTO, error) {
	var archive eventArchiveDTO
	var seededEventID sql.NullString
	var createdAt time.Time
	var updatedAt time.Time
	if err := a.db.QueryRow(ctx, `
		select id, event_id, report_id, settlement_id, seeded_event_id, status, note_count, created_at, updated_at
		from event_archives
		where event_id = $1
	`, eventID).Scan(&archive.ID, &archive.EventID, &archive.ReportID, &archive.SettlementID, &seededEventID, &archive.Status, &archive.NoteCount, &createdAt, &updatedAt); err != nil {
		return eventArchiveDTO{}, err
	}
	archive.SeededEventID = nullableString(seededEventID)

	participantRows, err := a.db.Query(ctx, `
		select id, archive_id, source_application_id, role_name, participant_name, status, created_at
		from event_archive_participants
		where archive_id = $1
		order by role_name asc, participant_name asc, source_application_id asc, id asc
	`, archive.ID)
	if err != nil {
		return eventArchiveDTO{}, err
	}
	defer participantRows.Close()

	participants := make([]eventArchiveParticipantDTO, 0)
	for participantRows.Next() {
		var participant eventArchiveParticipantDTO
		var participantCreatedAt time.Time
		if err := participantRows.Scan(&participant.ID, &participant.ArchiveID, &participant.SourceApplicationID, &participant.RoleName, &participant.ParticipantName, &participant.Status, &participantCreatedAt); err != nil {
			return eventArchiveDTO{}, err
		}
		participant.CreatedAt = participantCreatedAt.UTC().Format(time.RFC3339Nano)
		participants = append(participants, participant)
	}
	if err := participantRows.Err(); err != nil {
		return eventArchiveDTO{}, err
	}

	staffingRows, err := a.db.Query(ctx, `
		select id, archive_id, source_staffing_item_id, title, kind, status, assignee_name, created_at
		from event_archive_staffing_items
		where archive_id = $1
		order by case status
			when 'open' then 0
			when 'assigned' then 1
			when 'completed' then 2
			else 3
		end, title asc, source_staffing_item_id asc, id asc
	`, archive.ID)
	if err != nil {
		return eventArchiveDTO{}, err
	}
	defer staffingRows.Close()

	staffingItems := make([]eventArchiveStaffingItemDTO, 0)
	for staffingRows.Next() {
		var item eventArchiveStaffingItemDTO
		var assigneeName sql.NullString
		var createdAt time.Time
		if err := staffingRows.Scan(&item.ID, &item.ArchiveID, &item.SourceStaffingItemID, &item.Title, &item.Kind, &item.Status, &assigneeName, &createdAt); err != nil {
			return eventArchiveDTO{}, err
		}
		item.AssigneeName = nullableString(assigneeName)
		item.CreatedAt = createdAt.UTC().Format(time.RFC3339Nano)
		staffingItems = append(staffingItems, item)
	}
	if err := staffingRows.Err(); err != nil {
		return eventArchiveDTO{}, err
	}

	rows, err := a.db.Query(ctx, `
		select id, archive_id, body, created_by_person_id, created_at
		from event_archive_notes
		where archive_id = $1
		order by created_at asc, id asc
	`, archive.ID)
	if err != nil {
		return eventArchiveDTO{}, err
	}
	defer rows.Close()

	notes := make([]eventArchiveNoteDTO, 0)
	for rows.Next() {
		var note eventArchiveNoteDTO
		var createdAt time.Time
		if err := rows.Scan(&note.ID, &note.ArchiveID, &note.Body, &note.CreatedByPersonID, &createdAt); err != nil {
			return eventArchiveDTO{}, err
		}
		note.CreatedAt = createdAt.UTC().Format(time.RFC3339Nano)
		notes = append(notes, note)
	}
	if err := rows.Err(); err != nil {
		return eventArchiveDTO{}, err
	}

	archive.CreatedAt = createdAt.UTC().Format(time.RFC3339Nano)
	archive.UpdatedAt = updatedAt.UTC().Format(time.RFC3339Nano)
	archive.Participants = participants
	archive.StaffingItems = staffingItems
	archive.Notes = notes
	return archive, nil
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
		select e.id, e.workspace_id, e.title, e.starts_at, e.ends_at, e.public_description, e.location_display, e.image_url,
		       e.ticket_allocation, e.pricing_mode, e.ticket_price_cents, e.ticket_currency, e.status, e.public_slug,
		       (select count(*) from tickets t where t.event_id = e.id and t.payment_status <> 'cancelled') as reserved_count,
		       (select count(*) from tickets t where t.event_id = e.id and t.status = 'checked_in' and t.payment_status <> 'cancelled') as checked_in_count
		from events e
		where e.id = $1
	`, eventID).Scan(&row.ID, &row.WorkspaceID, &row.Title, &row.StartsAt, &row.EndsAt, &row.PublicDescription, &row.LocationDisplay, &row.ImageURL, &row.TicketAllocation, &row.PricingMode, &row.TicketPriceCents, &row.TicketCurrency, &row.Status, &row.PublicSlug, &row.ReservedCount, &row.CheckedInCount)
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
	if err := tx.QueryRow(ctx, `
		select e.id, e.workspace_id, e.title, e.starts_at, e.ends_at, e.public_description, e.location_display, e.image_url,
		       e.ticket_allocation, e.pricing_mode, e.ticket_price_cents, e.ticket_currency, e.status, e.public_slug,
		       (select count(*) from tickets t where t.event_id = e.id and t.payment_status <> 'cancelled') as reserved_count,
		       (select count(*) from tickets t where t.event_id = e.id and t.status = 'checked_in' and t.payment_status <> 'cancelled') as checked_in_count,
		       (select count(*) from event_staffing_items esi where esi.event_id = e.id and esi.status = 'open') as staffing_open_count,
		       (select count(*) from event_staffing_items esi where esi.event_id = e.id and esi.status = 'assigned') as staffing_assigned_count,
		       (select count(*) from event_staffing_items esi where esi.event_id = e.id and esi.status = 'completed') as staffing_completed_count,
		       (select count(*) from event_staffing_items esi where esi.event_id = e.id and esi.status = 'cancelled') as staffing_cancelled_count
		from events e
		where e.id = $1
		for update
	`, eventID).Scan(&row.ID, &row.WorkspaceID, &row.Title, &row.StartsAt, &row.EndsAt, &row.PublicDescription, &row.LocationDisplay, &row.ImageURL, &row.TicketAllocation, &row.PricingMode, &row.TicketPriceCents, &row.TicketCurrency, &row.Status, &row.PublicSlug, &row.ReservedCount, &row.CheckedInCount, &row.StaffingOpenCount, &row.StaffingAssignedCount, &row.StaffingCompletedCount, &row.StaffingCancelledCount); err != nil {
		return eventRow{}, err
	}
	return row, nil
}

func (a *App) eventDTOFromRow(row eventRow) eventDTO {
	dto := eventDTO{
		EndsAt:                 nullableTimeString(row.EndsAt),
		ID:                     row.ID,
		WorkspaceID:            row.WorkspaceID,
		Title:                  row.Title,
		StartsAt:               row.StartsAt.UTC().Format(time.RFC3339Nano),
		PublicDescription:      row.PublicDescription,
		LocationDisplay:        row.LocationDisplay,
		ImageURL:               nullableString(row.ImageURL),
		TicketAllocation:       row.TicketAllocation,
		PricingMode:            row.PricingMode,
		TicketPriceCents:       row.TicketPriceCents,
		TicketCurrency:         row.TicketCurrency,
		ReservedCount:          row.ReservedCount,
		CheckedInCount:         row.CheckedInCount,
		StaffingOpenCount:      row.StaffingOpenCount,
		StaffingAssignedCount:  row.StaffingAssignedCount,
		StaffingCompletedCount: row.StaffingCompletedCount,
		StaffingCancelledCount: row.StaffingCancelledCount,
		Status:                 row.Status,
	}
	if row.PublicSlug.Valid {
		slug := row.PublicSlug.String
		dto.PublicSlug = &slug
		url := a.publicEventURL(slug)
		dto.PublicURL = &url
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
		if currency != "usd" {
			return "", 0, "", fmt.Errorf("ticketCurrency must be usd for fixed events")
		}
		return "fixed", ticketPriceCents, "usd", nil
	default:
		return "", 0, "", fmt.Errorf("pricingMode must be free or fixed")
	}
}

func (a *App) loadPersonEmail(ctx context.Context, personID string) (string, error) {
	var email string
	if err := a.db.QueryRow(ctx, `select email from people where id = $1`, personID).Scan(&email); err != nil {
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
