package app

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type eventArchiveDTO struct {
	ID            string                        `json:"id"`
	EventID       string                        `json:"eventId"`
	ReportID      string                        `json:"reportId"`
	SettlementID  string                        `json:"settlementId"`
	SeededEventID *string                       `json:"seededEventId,omitempty"`
	Status        string                        `json:"status" enum:"private"`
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
	Status              string `json:"status" enum:"accepted,confirmed"`
	CreatedAt           string `json:"createdAt"`
}

type eventArchiveStaffingItemDTO struct {
	ID                   string  `json:"id"`
	ArchiveID            string  `json:"archiveId"`
	SourceStaffingItemID string  `json:"sourceStaffingItemId"`
	Title                string  `json:"title"`
	Kind                 string  `json:"kind" enum:"task,shift"`
	Status               string  `json:"status" enum:"open,assigned,completed,cancelled"`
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

type createArchiveNoteRequest struct {
	Body string `json:"body"`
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
			select id, workspace_id, title, starts_at, ends_at, time_zone, public_description, location_display,
			       ticket_allocation, pricing_mode, ticket_price_cents, ticket_currency, refund_note,
			       status, public_slug, created_by_person_id
			from events
			where id = $1
		`, seededEventID.String).Scan(
			&seeded.ID,
			&seeded.WorkspaceID,
			&seeded.Title,
			&seeded.StartsAt,
			&seeded.EndsAt,
			&seeded.TimeZone,
			&seeded.PublicDescription,
			&seeded.LocationDisplay,
			&seeded.TicketAllocation,
			&seeded.PricingMode,
			&seeded.TicketPriceCents,
			&seeded.TicketCurrency,
			&seeded.RefundNote,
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

	// A week later at the same time of day, also when the clocks change in between.
	seededStartsAt := event.StartsAt.In(showLocation(event.TimeZone, time.UTC)).AddDate(0, 0, 7)
	var seeded eventRow
	if err := tx.QueryRow(r.Context(), `
		insert into events (
			workspace_id, title, starts_at, public_description, location_display,
			ticket_allocation, pricing_mode, ticket_price_cents, ticket_currency,
			status, created_by_person_id, refund_note, time_zone
		)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'draft', $10, $11, $12)
		returning id, workspace_id, title, starts_at, ends_at, time_zone, public_description, location_display,
		          ticket_allocation, pricing_mode, ticket_price_cents, ticket_currency, refund_note,
		          status, public_slug, created_by_person_id
	`, event.WorkspaceID, event.Title, seededStartsAt, event.PublicDescription, event.LocationDisplay, event.TicketAllocation, event.PricingMode, event.TicketPriceCents, event.TicketCurrency, actorID, event.RefundNote, event.TimeZone).Scan(
		&seeded.ID,
		&seeded.WorkspaceID,
		&seeded.Title,
		&seeded.StartsAt,
		&seeded.EndsAt,
		&seeded.TimeZone,
		&seeded.PublicDescription,
		&seeded.LocationDisplay,
		&seeded.TicketAllocation,
		&seeded.PricingMode,
		&seeded.TicketPriceCents,
		&seeded.TicketCurrency,
		&seeded.RefundNote,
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
