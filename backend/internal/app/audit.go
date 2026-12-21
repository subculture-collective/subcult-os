package app

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// audit records an entry in the transaction carried by ctx, or on its own when
// there is none. New code that holds a transaction should use auditTx.
func (a *App) audit(ctx context.Context, actorPersonID, action, subjectType, subjectID string, metadata map[string]any) error {
	if tx, ok := ctx.Value(txContextKey{}).(pgx.Tx); ok && tx != nil {
		return insertAudit(ctx, tx, actorPersonID, action, subjectType, subjectID, metadata)
	}
	return insertAudit(ctx, a.db, actorPersonID, action, subjectType, subjectID, metadata)
}

// auditTx records an entry in the caller's transaction.
func auditTx(ctx context.Context, tx pgx.Tx, actorPersonID, action, subjectType, subjectID string, metadata map[string]any) error {
	return insertAudit(ctx, tx, actorPersonID, action, subjectType, subjectID, metadata)
}

type auditExecer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func insertAudit(ctx context.Context, db auditExecer, actorPersonID, action, subjectType, subjectID string, metadata map[string]any) error {
	var actor sql.NullString
	if actorPersonID != "" {
		actor = sql.NullString{String: actorPersonID, Valid: true}
	}
	var subject sql.NullString
	if subjectID != "" {
		subject = sql.NullString{String: subjectID, Valid: true}
	}
	if metadata == nil {
		metadata = map[string]any{}
	}
	encoded, err := json.Marshal(metadata)
	if err != nil {
		return err
	}

	_, err = db.Exec(ctx, `
		insert into audit_entries (actor_person_id, action, subject_type, subject_id, metadata)
		values ($1, $2, $3, $4, $5)
	`, actor, action, subjectType, subject, encoded)
	return err
}
