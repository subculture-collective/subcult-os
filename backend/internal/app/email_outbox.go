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
)

// txContextKey carries a transaction to audit and enqueueEmail. New code passes
// the transaction itself, to auditTx and enqueueEmailTx: forgetting this value
// silently takes a second connection.
type txContextKey struct{}

// outgoingEmail is one message to queue. WorkspaceID is optional for
// transactional mail and required for announcements.
type outgoingEmail struct {
	Recipient, Subject, Body string
	RelatedType, RelatedID   string
	WorkspaceID              string
}

// isMailingSQL is true for an email_outbox row that is one of many alike, which nobody
// is waiting for. All other mail goes first: a sign-up link, for example, stops working.
const isMailingSQL = `(purpose = 'announcement' or related_type in ('event_cancellation', 'event_postponement', 'event_move'))`

// waitsForBlockSQL is true for an email_outbox row of an announcement whose workspace is
// blocked. It waits until the block is lifted, or until it expires.
var waitsForBlockSQL = `(purpose = 'announcement' and ` + inBlockedWorkspaceSQL("workspace_id") + `)`

// enqueueEmail queues one message and returns its outbox ID. It is the only
// insert into email_outbox, so it is the one place that decides delivery status,
// sender, reply-to, provider and expiry. The purpose decides whether the sender
// checks consent, so every caller states it and an unknown one is an error. It
// joins the transaction in ctx when there is one; with a transaction in hand,
// use enqueueEmailTx.
func (a *App) enqueueEmail(ctx context.Context, purpose string, email outgoingEmail) (string, error) {
	if tx, ok := ctx.Value(txContextKey{}).(pgx.Tx); ok && tx != nil {
		return a.enqueueEmailTx(ctx, tx, purpose, email)
	}
	return a.insertEmail(ctx, a.db, purpose, email)
}

// enqueueEmailTx queues one message in the caller's transaction.
func (a *App) enqueueEmailTx(ctx context.Context, tx pgx.Tx, purpose string, email outgoingEmail) (string, error) {
	return a.insertEmail(ctx, tx, purpose, email)
}

func (a *App) insertEmail(ctx context.Context, q queryRower, purpose string, email outgoingEmail) (string, error) {
	switch purpose {
	case consentPurposeTransactional:
	case consentPurposeAnnouncement:
		if email.WorkspaceID == "" {
			return "", errors.New("announcement email needs a workspace")
		}
	default:
		return "", fmt.Errorf("unknown email purpose %q", purpose)
	}
	status := "held"
	if a.config.MailDeliveryEnabled {
		status = "pending"
	}
	const insert = `insert into email_outbox
		(recipient_email, subject, body, related_type, related_id, delivery_status, sender_address, reply_to_address, provider, purpose, workspace_id, expires_at)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,
		 least(now()+interval '23 hours', coalesce((select expires_at from identity_challenges where id=$5),now()+interval '23 hours')))
		returning id::text`
	args := []any{
		email.Recipient, email.Subject, email.Body, email.RelatedType, sql.NullString{String: email.RelatedID, Valid: email.RelatedID != ""}, status,
		a.config.MailFrom, a.config.MailReplyTo, a.config.mailProvider(), purpose, sql.NullString{String: email.WorkspaceID, Valid: email.WorkspaceID != ""},
	}
	var id string
	err := q.QueryRow(ctx, insert, args...).Scan(&id)
	return id, err
}

type emailOutboxDTO struct {
	ID             string  `json:"id"`
	RecipientEmail string  `json:"recipientEmail"`
	Subject        string  `json:"subject"`
	Body           string  `json:"body"`
	RelatedType    string  `json:"relatedType"`
	RelatedID      *string `json:"relatedId"`
	CreatedAt      string  `json:"createdAt"`
}

func (a *App) handleDevEmailOutbox(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	if strings.EqualFold(a.config.AppEnv, "production") {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	personID, ok := a.requirePersonID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	// The development outbox is a debugging aid, not a mail admin view. A
	// signed-in person may only see messages addressed to their own account
	// email, their own identity challenges, or messages that belong to a
	// workspace they are currently a member of (invitations and ticket
	// confirmations for that workspace's events). Nothing else is listed,
	// so one tenant cannot read another tenant's plaintext recipients.
	rows, err := a.db.Query(r.Context(), `
		with caller as (
			select lower(email) as email from people where id = $1
		), memberships as (
			select workspace_id from workspace_members
			where person_id = $1 and removed_at is null
			  and revoked_at is null and (expires_at is null or expires_at > now())
		)
		select o.id, o.recipient_email, o.subject, o.body, o.related_type, o.related_id, o.created_at
		from email_outbox o
		where lower(o.recipient_email) = (select email from caller)
		   or (o.related_type in ('identity_verification', 'identity_recovery')
		       and o.related_id in (select id from identity_challenges where person_id = $1))
		   or (o.related_type = 'workspace_invitation'
		       and o.related_id in (select id from workspace_invitations where workspace_id in (select workspace_id from memberships)))
		   or (o.related_type = 'ticket'
		       and o.related_id in (
		         select t.id from tickets t join events e on e.id = t.event_id
		         where e.workspace_id in (select workspace_id from memberships)))
		order by o.created_at desc
		limit 25
	`, personID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load email outbox")
		return
	}
	defer rows.Close()

	out := make([]emailOutboxDTO, 0)
	for rows.Next() {
		var item emailOutboxDTO
		var relatedID sql.NullString
		var createdAt time.Time
		if err := rows.Scan(&item.ID, &item.RecipientEmail, &item.Subject, &item.Body, &item.RelatedType, &relatedID, &createdAt); err != nil {
			writeError(w, http.StatusInternalServerError, "could not scan email outbox")
			return
		}
		if relatedID.Valid {
			item.RelatedID = &relatedID.String
		}
		item.CreatedAt = createdAt.UTC().Format(time.RFC3339Nano)
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not read email outbox")
		return
	}

	writeJSON(w, http.StatusOK, out)
}
