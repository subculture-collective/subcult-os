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

var errGuestsArePaying = refuse(http.StatusConflict, "Someone is still paying for a ticket. We are ending their checkout now. Try again in about five minutes.")

func (a *App) handleEndOfNight(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	var event *lockedEvent
	var report eventReportDTO
	err := a.runOperatorCommand(r, permCloseEvents, func(tx pgx.Tx) (workspaceID string, err error) {
		if event, err = a.lockEvent(r.Context(), tx, r.PathValue("eventID")); err != nil {
			return "", err
		}
		return event.WorkspaceID, nil
	}, func(tx pgx.Tx, actorID string) (err error) {
		report, err = a.closeOutEvent(r.Context(), tx, event, actorID)
		return err
	})
	if errors.Is(err, errGuestsArePaying) {
		// The refusal undid everything else, so this is a change of its own.
		if endErr := pgx.BeginFunc(r.Context(), a.db, func(tx pgx.Tx) error {
			return endOpenCheckouts(r.Context(), tx, event.ID)
		}); endErr != nil {
			err = endErr
		}
	}
	if err != nil {
		writeCommandError(w, err, "could not close event")
		return
	}
	writeJSON(w, http.StatusOK, report)
}

// closeOutEvent closes the event and stores its report, settlement and archive.
// Repeating it returns the stored report.
func (a *App) closeOutEvent(ctx context.Context, tx pgx.Tx, event *lockedEvent, actorID string) (eventReportDTO, error) {
	var report eventReportDTO
	wasOpen := event.lifecycle().IsPublished() || event.lifecycle().IsCancelled()
	closed, err := event.close(ctx)
	if err != nil {
		return report, err
	}

	var reportID string
	var snapshot []byte
	err = tx.QueryRow(ctx, `select id, snapshot from event_reports where event_id = $1`, event.ID).Scan(&reportID, &snapshot)
	if err == nil {
		if closed {
			if err := auditTx(ctx, tx, actorID, "event.end_of_night", "event", event.ID, map[string]any{
				"workspaceId": event.WorkspaceID,
				"reportId":    reportID,
			}); err != nil {
				return report, err
			}
		}
		if err := a.archiveClosedEvent(ctx, tx, event.ID, reportID, actorID); err != nil {
			return report, err
		}
		return report, json.Unmarshal(snapshot, &report)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return report, err
	}
	if !wasOpen {
		return report, refuse(http.StatusConflict, "event is not published")
	}

	actorEmail, err := loadPersonEmail(ctx, tx, actorID)
	if err != nil {
		return report, err
	}
	generatedAt := time.Now().UTC()
	var counts settlementTicketCounts
	var paying int
	if err := tx.QueryRow(ctx, `
		select
			coalesce(sum(case when payment_status = 'paid' then amount_cents else 0 end), 0),
			count(*) filter (where payment_status = 'paid'),
			count(*) filter (where payment_status = 'pending'),
			count(*) filter (where payment_status = 'cancelled'),
			count(*) filter (where payment_status = 'free'),
			count(*) filter (where payment_status not in ('cancelled', 'refunded')),
			count(*) filter (where status = 'checked_in' and payment_status <> 'cancelled'),
			count(*) filter (where status <> 'checked_in' and payment_status in ('paid', 'free')),
			-- A checkout that ended with a payment problem waits for a person, not for the guest.
			count(*) filter (where payment_status = 'pending' and not exists (
			  select 1 from payment_checkout_attempts a join payment_webhook_events e on e.id = a.provider_session_id
			  where a.ticket_id = tickets.id))
		from tickets
		where event_id = $1
	`, event.ID).Scan(&counts.GrossPaidRevenueCents, &counts.PaidTicketCount, &counts.PendingTicketCount, &counts.CancelledTicketCount, &counts.FreeTicketCount, &counts.ReservedCount, &counts.CheckedInCount, &counts.NoShowCount, &paying); err != nil {
		return report, err
	}
	if paying > 0 {
		return report, errGuestsArePaying
	}
	report = settlementReportFromCounts(a.publicEventURL(a.publicSlugValue(event.eventRow)), event.eventRow, counts, generatedAt, actorEmail)
	if event.CancelledAt.Valid {
		report.NoShows = 0 // There was no show to miss.
	}
	if report.DoorLinks, err = loadDoorLinkCheckIns(ctx, tx, event.ID); err != nil {
		return report, err
	}
	payload, err := json.Marshal(report)
	if err != nil {
		return report, err
	}
	if err := tx.QueryRow(ctx, `
		insert into event_reports (event_id, generated_by_person_id, snapshot)
		values ($1, $2, $3)
		returning id
	`, event.ID, actorID, payload).Scan(&report.ID); err != nil {
		return report, err
	}
	// The stored report carries its own ID.
	if payload, err = json.Marshal(report); err != nil {
		return report, err
	}
	if _, err := tx.Exec(ctx, `update event_reports set snapshot = $2 where id = $1`, report.ID, payload); err != nil {
		return report, err
	}
	if _, err := tx.Exec(ctx, `
		insert into event_settlements (
			event_id, currency, gross_paid_revenue_cents, paid_ticket_count, pending_ticket_count,
			cancelled_ticket_count, free_ticket_count, reserved_count, status, generated_at, generated_by_person_id
		)
		values ($1, $2, $3, $4, $5, $6, $7, $8, 'open', $9, $10)
		on conflict (event_id) do nothing
	`, event.ID, report.SettlementSummary.Currency, report.SettlementSummary.GrossPaidRevenueCents, report.SettlementSummary.PaidTicketCount, report.SettlementSummary.PendingTicketCount, report.SettlementSummary.CancelledTicketCount, report.SettlementSummary.FreeTicketCount, report.SettlementSummary.ReservedCount, generatedAt, actorID); err != nil {
		return report, err
	}
	if err := a.archiveClosedEvent(ctx, tx, event.ID, report.ID, actorID); err != nil {
		return report, err
	}
	return report, auditTx(ctx, tx, actorID, "event.end_of_night", "event", event.ID, map[string]any{
		"workspaceId":      event.WorkspaceID,
		"reportId":         report.ID,
		"ticketsReserved":  counts.ReservedCount,
		"ticketsCheckedIn": counts.CheckedInCount,
		"noShows":          report.NoShows,
	})
}

// archiveClosedEvent creates the event's archive unless it already has one.
func (a *App) archiveClosedEvent(ctx context.Context, tx pgx.Tx, eventID, reportID, actorID string) error {
	archiveID, created, err := a.ensureEventArchive(ctx, tx, eventID, reportID, actorID)
	if err != nil || !created {
		return err
	}
	if err := a.snapshotArchiveParticipants(ctx, tx, eventID, archiveID); err != nil {
		return err
	}
	return a.snapshotArchiveStaffingItems(ctx, tx, eventID, archiveID)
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
