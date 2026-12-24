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

type eventSettlementAdjustmentDTO struct {
	ID                string  `json:"id"`
	SettlementID      string  `json:"settlementId"`
	AmountCents       int     `json:"amountCents"`
	Label             string  `json:"label"`
	Reason            string  `json:"reason"`
	CreatedByPersonID string  `json:"createdByPersonId"`
	CreatedByName     *string `json:"createdByName"`
	CreatedAt         string  `json:"createdAt"`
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
	Status                string                         `json:"status" enum:"open,finalized"`
	GeneratedAt           string                         `json:"generatedAt"`
	FinalizedAt           *string                        `json:"finalizedAt,omitempty"`
	FinalizedByPersonID   *string                        `json:"finalizedByPersonId,omitempty"`
	FinalizedByName       *string                        `json:"finalizedByName"`
	Adjustments           []eventSettlementAdjustmentDTO `json:"adjustments"`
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
	CreatedByName     *string
	CreatedAt         time.Time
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
		writeError(w, http.StatusBadRequest, "Enter an amount other than zero.")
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
	var finalizedByName *string
	if err := a.db.QueryRow(ctx, `
		select id, event_id, currency, gross_paid_revenue_cents, paid_ticket_count,
		       pending_ticket_count, cancelled_ticket_count, free_ticket_count, reserved_count,
		       status, generated_at, finalized_at, finalized_by_person_id, `+personNameSQL("finalized_by_person_id")+`
		from event_settlements
		where event_id = $1
	`, eventID).Scan(&row.ID, &row.EventID, &row.Currency, &row.GrossPaidRevenueCents, &row.PaidTicketCount, &row.PendingTicketCount, &row.CancelledTicketCount, &row.FreeTicketCount, &row.ReservedCount, &row.Status, &row.GeneratedAt, &row.FinalizedAt, &row.FinalizedByPersonID, &finalizedByName); err != nil {
		return eventSettlementDTO{}, err
	}

	rows, err := a.db.Query(ctx, `
		select id, settlement_id, amount_cents, label, reason, created_by_person_id, `+personNameSQL("created_by_person_id")+`, created_at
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
		if err := rows.Scan(&adjustment.ID, &adjustment.SettlementID, &adjustment.AmountCents, &adjustment.Label, &adjustment.Reason, &adjustment.CreatedByPersonID, &adjustment.CreatedByName, &adjustment.CreatedAt); err != nil {
			return eventSettlementDTO{}, err
		}
		adjustments = append(adjustments, eventSettlementAdjustmentDTO{
			ID:                adjustment.ID,
			SettlementID:      adjustment.SettlementID,
			AmountCents:       adjustment.AmountCents,
			Label:             adjustment.Label,
			Reason:            adjustment.Reason,
			CreatedByPersonID: adjustment.CreatedByPersonID,
			CreatedByName:     adjustment.CreatedByName,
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
		FinalizedByName:       finalizedByName,
		Adjustments:           adjustments,
	}, nil
}
