package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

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

func (a *App) handleEndOfNight(w http.ResponseWriter, r *http.Request) {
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
		writeEventChangeError(w, err, "could not load event")
		return
	}
	actorID, _, ok := a.requireWorkspaceRoleWith(r, tx, event.WorkspaceID, "owner")
	if !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	wasPublished := event.lifecycle().IsPublished()
	// Closing first is safe: nothing is saved unless the whole transaction is.
	closed, err := event.close(r.Context())
	if err != nil {
		writeEventChangeError(w, err, "could not close event")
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
		if closed {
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

	if !wasPublished {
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
	report := settlementReportFromCounts(a.publicEventURL(a.publicSlugValue(event.eventRow)), event.eventRow, settlementTicketCounts{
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
	txCtx := context.WithValue(r.Context(), txContextKey{}, tx)
	if err := a.audit(txCtx, actorID, "event.end_of_night", "event", event.ID, map[string]any{
		"workspaceId":      event.WorkspaceID,
		"reportId":         report.ID,
		"ticketsReserved":  reservedCount,
		"ticketsCheckedIn": checkedInCount,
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
