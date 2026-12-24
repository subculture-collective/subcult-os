package app

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// SIGNAL-01 (issue #24): one scoped announcement channel and delivery
// worker, built entirely on the existing CONSENT-01 (consent.md) and
// transactional-email (transactional-email.md) machinery. See
// docs/development/announcements.md for the channel decision, the
// dispatch algorithm and the withdraw-link design.

const (
	announcementStatusDraft       = "draft"
	announcementStatusScheduled   = "scheduled"
	announcementStatusCancelled   = "cancelled"
	announcementStatusDispatching = "dispatching"
	announcementStatusDispatched  = "dispatched"
)

var errAnnouncementNotFound = errors.New("announcement not found")

type announcementDTO struct {
	ID                   string         `json:"id"`
	Subject              string         `json:"subject"`
	Body                 string         `json:"body"`
	Status               string         `json:"status" enum:"draft,scheduled,cancelled,dispatching,dispatched"`
	ScheduledFor         *string        `json:"scheduledFor,omitempty"`
	CancelledAt          *string        `json:"cancelledAt,omitempty"`
	DispatchedAt         *string        `json:"dispatchedAt,omitempty"`
	RecipientCount       int            `json:"recipientCount"`
	WithheldCount        int            `json:"withheldCount"`
	EstimatedCostCents   int            `json:"estimatedCostCents"`
	CreatedAt            string         `json:"createdAt"`
	UpdatedAt            string         `json:"updatedAt"`
	DeliveryStatusCounts map[string]int `json:"deliveryStatusCounts"`
	// ChannelHandoffs is the Backline half of the outcome ledger (#221).
	ChannelHandoffs []channelHandoffDTO `json:"channelHandoffs"`
	// DeliveryPath is set at dispatch; ListmonkStatusCounts is the listmonk
	// half of the ledger (#220): counts only, never an address.
	DeliveryPath         *string        `json:"deliveryPath,omitempty" enum:"native,listmonk"`
	ListmonkStatusCounts map[string]int `json:"listmonkStatusCounts"`
}

type announcementPreviewDTO struct {
	Subject            string `json:"subject"`
	Body               string `json:"body"`
	RecipientCount     int    `json:"recipientCount"`
	EstimatedCostCents int    `json:"estimatedCostCents"`
	// DeliveryPath is the path dispatch would choose now: "listmonk" while a
	// listmonk binding is active (#220), otherwise "native". WithheldCount
	// counts verified, unwithdrawn grants that path would not use
	// (suppressed, or not accepted by the binding's consent policy).
	DeliveryPath       string `json:"deliveryPath" enum:"native,listmonk"`
	WithheldCount      int    `json:"withheldCount"`
	ListmonkConfigured bool   `json:"listmonkConfigured"`
}

// announcementAudience counts the workspace's verified, unwithdrawn
// announcement-purpose email grants that the current delivery path would use
// and those it would withhold. Natively that is grants without a listmonk
// scope whose address is not suppressed; with an active listmonk binding it
// is grants the binding's policy accepts (see listmonkGrantPolicy). Dispatch
// applies the same rules per recipient. It never returns an address.
func (a *App) announcementAudience(ctx context.Context, workspaceID string) (path string, eligible, withheld int, err error) {
	path = deliveryPathNative
	var bindingID string
	err = a.db.QueryRow(ctx, `select id::text from announcement_channel_bindings where workspace_id = $1 and channel = $2 and revoked_at is null`,
		workspaceID, channelListmonkName).Scan(&bindingID)
	switch {
	case err == nil:
		path = deliveryPathListmonk
	case !errors.Is(err, pgx.ErrNoRows):
		return path, 0, 0, err
	}
	accepted, args := `g.listmonk_binding_id is null`, []any{workspaceID, consentPurposeAnnouncement}
	if path == deliveryPathListmonk {
		accepted = `exists (select 1 from announcement_channel_bindings b where b.id = $3 and ` + listmonkGrantPolicy + `)`
		args = append(args, bindingID)
	}
	err = a.db.QueryRow(ctx, `
		select count(*) filter (where ok), count(*) filter (where not ok)
		from (
			select (`+accepted+`) and not exists (
			         select 1 from email_suppressions s where s.recipient_email = g.recipient_address) as ok
			from consent_grants g
			where g.workspace_id = $1 and g.channel = 'email' and g.purpose = $2
			  and g.verified_at is not null and g.withdrawn_at is null
		) audience
	`, args...).Scan(&eligible, &withheld)
	return path, eligible, withheld, err
}

type announcementTextRequest struct {
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

const (
	maxAnnouncementSubject = 150
	maxAnnouncementBody    = 10_000
)

// readAnnouncementText reads and checks the words of a draft. It answers the request itself
// when it refuses them.
func readAnnouncementText(w http.ResponseWriter, r *http.Request) (subject, body string, ok bool) {
	var req announcementTextRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return "", "", false
	}
	subject, body = strings.Join(strings.Fields(req.Subject), " "), strings.TrimSpace(req.Body)
	refusal := ""
	switch {
	case subject == "":
		refusal = "Write a subject."
	case utf8.RuneCountInString(subject) > maxAnnouncementSubject:
		refusal = "Shorten the subject to 150 characters."
	case body == "":
		refusal = "Write the text of the announcement."
	case utf8.RuneCountInString(body) > maxAnnouncementBody:
		refusal = "Shorten the text to 10,000 characters."
	default:
		return subject, body, true
	}
	writeError(w, http.StatusBadRequest, refusal)
	return "", "", false
}

// handleCreateAnnouncement drafts a new announcement. Drafting never
// resolves an audience or enqueues anything; that happens at schedule
// time (preview) and dispatch time (send), respectively.
func (a *App) handleCreateAnnouncement(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	workspaceID := r.PathValue("workspaceID")
	actorID, ok := a.requirePermission(r, workspaceID, permManageAnnouncements)
	if !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	subject, body, ok := readAnnouncementText(w, r)
	if !ok {
		return
	}

	var id string
	if err := a.db.QueryRow(r.Context(), `
		insert into announcements (workspace_id, subject, body, created_by_person_id)
		values ($1, $2, $3, $4)
		returning id::text
	`, workspaceID, subject, body, actorID).Scan(&id); err != nil {
		writeError(w, http.StatusInternalServerError, "could not create announcement")
		return
	}

	dto, err := a.loadAnnouncementDTO(r.Context(), workspaceID, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load announcement")
		return
	}
	writeJSON(w, http.StatusOK, dto)
}

// handleUpdateAnnouncement changes the words of a draft. Scheduling approves them, so an
// announcement that has a time keeps its words.
func (a *App) handleUpdateAnnouncement(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	workspaceID, announcementID := r.PathValue("workspaceID"), r.PathValue("announcementID")
	if _, ok := a.requirePermission(r, workspaceID, permManageAnnouncements); !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	subject, body, ok := readAnnouncementText(w, r)
	if !ok {
		return
	}
	result, err := a.db.Exec(r.Context(), `
		update announcements set subject = $3, body = $4, updated_at = now()
		where id = $1 and workspace_id = $2 and status = $5
	`, announcementID, workspaceID, subject, body, announcementStatusDraft)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not save announcement")
		return
	}
	dto, err := a.loadAnnouncementDTO(r.Context(), workspaceID, announcementID)
	if errors.Is(err, errAnnouncementNotFound) {
		writeError(w, http.StatusNotFound, "announcement not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load announcement")
		return
	}
	if result.RowsAffected() == 0 {
		writeError(w, http.StatusConflict, "Only a draft can be changed. Cancel this announcement and write a new one.")
		return
	}
	writeJSON(w, http.StatusOK, dto)
}

// handlePreviewAnnouncement returns the subject, body, current eligible
// recipient count and estimated cost, without ever returning an address.
func (a *App) handlePreviewAnnouncement(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	workspaceID := r.PathValue("workspaceID")
	if _, ok := a.requirePermission(r, workspaceID, permManageAnnouncements); !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	announcementID := r.PathValue("announcementID")

	var subject, body string
	if err := a.db.QueryRow(r.Context(), `
		select subject, body from announcements where id = $1 and workspace_id = $2
	`, announcementID, workspaceID).Scan(&subject, &body); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "announcement not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not load announcement")
		return
	}

	path, count, withheld, err := a.announcementAudience(r.Context(), workspaceID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not compute announcement audience")
		return
	}

	writeJSON(w, http.StatusOK, announcementPreviewDTO{
		Subject:            subject,
		Body:               body,
		RecipientCount:     count,
		EstimatedCostCents: count * a.config.AnnouncementUnitCostCents,
		DeliveryPath:       path,
		WithheldCount:      withheld,
		ListmonkConfigured: a.config.listmonkRelayConfigured(),
	})
}

type scheduleAnnouncementRequest struct {
	ScheduledFor string `json:"scheduledFor"`
}

// handleScheduleAnnouncement requires an explicit future scheduledFor and
// moves the announcement from draft (or an already-scheduled row, to
// reschedule) to scheduled. It never resolves the audience itself: that
// happens again, freshly, at dispatch time, so a grant withdrawn between
// scheduling and dispatch is never counted.
func (a *App) handleScheduleAnnouncement(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	workspaceID := r.PathValue("workspaceID")
	if _, ok := a.requirePermission(r, workspaceID, permManageAnnouncements); !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	if err := refuseIfBlocked(r.Context(), a.db, workspaceID); err != nil {
		writeCommandError(w, err, "could not schedule announcement")
		return
	}
	announcementID := r.PathValue("announcementID")

	var req scheduleAnnouncementRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	scheduledFor, err := time.Parse(time.RFC3339, strings.TrimSpace(req.ScheduledFor))
	if err != nil {
		writeError(w, http.StatusBadRequest, "scheduledFor must be an RFC3339 timestamp")
		return
	}
	if !scheduledFor.After(time.Now()) {
		writeError(w, http.StatusBadRequest, "Choose a time in the future.")
		return
	}

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not schedule announcement")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()
	result, err := tx.Exec(r.Context(), `
		update announcements set status = $3, scheduled_for = $4, updated_at = now()
		where id = $1 and workspace_id = $2 and status in ($5, $3)
	`, announcementID, workspaceID, announcementStatusScheduled, scheduledFor.UTC(), announcementStatusDraft)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not schedule announcement")
		return
	}
	if result.RowsAffected() == 1 {
		// A Backline handoff the receiver may already hold keeps its time;
		// one it has not seen follows the new schedule. The rows are locked
		// so a worker cannot claim one between this check and the update.
		sent, pending, err := lockAnnouncementHandoffsForReschedule(r.Context(), tx, announcementID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not schedule announcement")
			return
		}
		if sent {
			writeError(w, http.StatusConflict, "This announcement already went to Backline with its time. Cancel it and write a new one.")
			return
		}
		moved, err := tx.Exec(r.Context(), `
			update announcement_channel_handoffs
			set deliver_at = $2, expires_at = $2::timestamptz + make_interval(secs => $3), updated_at = now()
			where announcement_id = $1 and operation = 'publish' and status = 'pending' and not receiver_may_hold
		`, announcementID, scheduledFor.UTC().Truncate(time.Second), backlineDeliveryWindow.Seconds())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not schedule announcement")
			return
		}
		if moved.RowsAffected() != int64(pending) {
			writeError(w, http.StatusConflict, "This announcement already went to Backline with its time. Cancel it and write a new one.")
			return
		}
		if err := tx.Commit(r.Context()); err != nil {
			writeError(w, http.StatusInternalServerError, "could not schedule announcement")
			return
		}
	}
	if result.RowsAffected() == 0 {
		if _, loadErr := a.loadAnnouncementDTO(r.Context(), workspaceID, announcementID); errors.Is(loadErr, errAnnouncementNotFound) {
			writeError(w, http.StatusNotFound, "announcement not found")
			return
		}
		writeError(w, http.StatusConflict, "This announcement was already sent or cancelled. Reload the page.")
		return
	}

	dto, err := a.loadAnnouncementDTO(r.Context(), workspaceID, announcementID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load announcement")
		return
	}
	writeJSON(w, http.StatusOK, dto)
}

// handleCancelAnnouncement is allowed while draft or scheduled, and never
// after dispatch has started (dispatching or dispatched): once dispatch
// has claimed the row, cancellation can no longer prevent anything from
// being enqueued, and the delivery ledger becomes the source of truth.
func (a *App) handleCancelAnnouncement(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	workspaceID := r.PathValue("workspaceID")
	actorID, ok := a.requirePermission(r, workspaceID, permManageAnnouncements)
	if !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	announcementID := r.PathValue("announcementID")

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not cancel announcement")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()
	result, err := tx.Exec(r.Context(), `
		update announcements
		set status = $3, cancelled_at = now(), cancelled_by_person_id = $4, updated_at = now()
		where id = $1 and workspace_id = $2 and status in ($5, $6)
	`, announcementID, workspaceID, announcementStatusCancelled, actorID, announcementStatusDraft, announcementStatusScheduled)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not cancel announcement")
		return
	}
	if result.RowsAffected() == 1 {
		// Withdraw Backline handoffs in the same transaction: unsent ones are
		// cancelled locally, sent ones become cancel messages.
		if err := requestHandoffCancellation(r.Context(), tx, "announcement_id", announcementID); err != nil {
			writeError(w, http.StatusInternalServerError, "could not cancel announcement")
			return
		}
		if err := tx.Commit(r.Context()); err != nil {
			writeError(w, http.StatusInternalServerError, "could not cancel announcement")
			return
		}
	}
	if result.RowsAffected() == 0 {
		if _, loadErr := a.loadAnnouncementDTO(r.Context(), workspaceID, announcementID); errors.Is(loadErr, errAnnouncementNotFound) {
			writeError(w, http.StatusNotFound, "announcement not found")
			return
		}
		writeError(w, http.StatusConflict, "This announcement was already sent or cancelled. Reload the page.")
		return
	}

	dto, err := a.loadAnnouncementDTO(r.Context(), workspaceID, announcementID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load announcement")
		return
	}
	writeJSON(w, http.StatusOK, dto)
}

func (a *App) handleListAnnouncements(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	workspaceID := r.PathValue("workspaceID")
	if _, ok := a.requirePermission(r, workspaceID, permManageAnnouncements); !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}

	rows, err := a.db.Query(r.Context(), `
		select id::text from announcements where workspace_id = $1 order by created_at desc
	`, workspaceID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load announcements")
		return
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			writeError(w, http.StatusInternalServerError, "could not load announcements")
			return
		}
		ids = append(ids, id)
	}
	closeErr := rows.Err()
	rows.Close()
	if closeErr != nil {
		writeError(w, http.StatusInternalServerError, "could not load announcements")
		return
	}

	out := make([]announcementDTO, 0, len(ids))
	for _, id := range ids {
		dto, err := a.loadAnnouncementDTO(r.Context(), workspaceID, id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not load announcement")
			return
		}
		out = append(out, dto)
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *App) handleGetAnnouncement(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	workspaceID := r.PathValue("workspaceID")
	if _, ok := a.requirePermission(r, workspaceID, permManageAnnouncements); !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	dto, err := a.loadAnnouncementDTO(r.Context(), workspaceID, r.PathValue("announcementID"))
	if err != nil {
		if errors.Is(err, errAnnouncementNotFound) {
			writeError(w, http.StatusNotFound, "announcement not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not load announcement")
		return
	}
	writeJSON(w, http.StatusOK, dto)
}

// loadAnnouncementDTO loads one announcement scoped to workspaceID, plus
// its delivery outcome counts joined from email_outbox.delivery_status via
// announcement_deliveries — counts only, never a recipient address.
func (a *App) loadAnnouncementDTO(ctx context.Context, workspaceID, announcementID string) (announcementDTO, error) {
	var dto announcementDTO
	var scheduledFor, cancelledAt, dispatchedAt sql.NullTime
	var createdAt, updatedAt time.Time
	err := a.db.QueryRow(ctx, `
		select id::text, subject, body, status, scheduled_for, cancelled_at, dispatched_at,
		       recipient_count, withheld_count, estimated_cost_cents, created_at, updated_at, delivery_path
		from announcements where id = $1 and workspace_id = $2
	`, announcementID, workspaceID).Scan(
		&dto.ID, &dto.Subject, &dto.Body, &dto.Status, &scheduledFor, &cancelledAt, &dispatchedAt,
		&dto.RecipientCount, &dto.WithheldCount, &dto.EstimatedCostCents, &createdAt, &updatedAt, &dto.DeliveryPath)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return announcementDTO{}, errAnnouncementNotFound
		}
		return announcementDTO{}, err
	}
	dto.ScheduledFor = formatNullableTime(scheduledFor)
	dto.CancelledAt = formatNullableTime(cancelledAt)
	dto.DispatchedAt = formatNullableTime(dispatchedAt)
	dto.CreatedAt = createdAt.UTC().Format(time.RFC3339Nano)
	dto.UpdatedAt = updatedAt.UTC().Format(time.RFC3339Nano)

	dto.DeliveryStatusCounts = map[string]int{}
	rows, err := a.db.Query(ctx, `
		select o.delivery_status, count(*)
		from announcement_deliveries d
		join email_outbox o on o.id = d.outbox_id
		where d.announcement_id = $1
		group by o.delivery_status
	`, announcementID)
	if err != nil {
		return announcementDTO{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return announcementDTO{}, err
		}
		dto.DeliveryStatusCounts[status] = count
	}
	if err := rows.Err(); err != nil {
		return announcementDTO{}, err
	}
	rows.Close()
	if dto.ChannelHandoffs, err = a.loadAnnouncementHandoffs(ctx, announcementID); err != nil {
		return announcementDTO{}, err
	}
	if dto.ListmonkStatusCounts, err = a.loadListmonkStatusCounts(ctx, announcementID); err != nil {
		return announcementDTO{}, err
	}
	return dto, nil
}
