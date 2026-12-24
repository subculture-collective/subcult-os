package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// WorkspaceBlock is what workspace-block prints.
type WorkspaceBlock struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	BlockedReason *string `json:"blockedReason"`
	Changed       bool    `json:"changed"`
}

// RunWorkspaceBlock blocks a workspace, or lifts the block when reason is empty. The
// workspace is named by its ID, or by the address of one of its events.
func RunWorkspaceBlock(ctx context.Context, db *pgxpool.Pool, workspaceID, eventAddress, reason string) (WorkspaceBlock, error) {
	reason, err := operatorReason(reason)
	if err != nil {
		return WorkspaceBlock{}, err
	}
	var result WorkspaceBlock
	err = pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if eventAddress != "" {
			eventID, err := eventIDByAddress(ctx, tx, eventAddress)
			if err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, `select workspace_id from events where id = $1`, eventID).Scan(&workspaceID); err != nil {
				return err
			}
		}
		var current sql.NullString
		err := tx.QueryRow(ctx, `select id, name, blocked_reason from workspaces where id::text = $1 for update`, workspaceID).
			Scan(&result.ID, &result.Name, &current)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("no workspace has the ID %q", workspaceID)
		}
		if err != nil {
			return err
		}
		next := sql.NullString{String: reason, Valid: reason != ""}
		result.BlockedReason, result.Changed = nullableString(next), next != current
		if !result.Changed {
			return nil
		}
		if _, err := tx.Exec(ctx, `update workspaces set blocked_reason = $2 where id = $1`, result.ID, next); err != nil {
			return err
		}
		if reason == "" {
			return auditTx(ctx, tx, "", "workspace.unblocked", "workspace", result.ID, nil)
		}
		return auditTx(ctx, tx, "", "workspace.blocked", "workspace", result.ID, map[string]any{"reason": reason})
	})
	return result, err
}

// inBlockedWorkspaceSQL is true for a row whose workspace, named by this column, is blocked.
func inBlockedWorkspaceSQL(workspaceID string) string {
	return `exists (select 1 from workspaces blocked where blocked.id = ` + workspaceID + ` and blocked.blocked_reason is not null)`
}

// refuseIfBlocked stops what a blocked workspace may not do: write to people who are not
// its guests or members yet. Its guests keep their tickets, so everything about those
// goes on. Call it only after the permission check, because the refusal has the reason.
func refuseIfBlocked(ctx context.Context, q queryRower, workspaceID string) error {
	var reason sql.NullString
	if err := q.QueryRow(ctx, `select blocked_reason from workspaces where id = $1`, workspaceID).Scan(&reason); err != nil {
		return err
	}
	if reason.Valid {
		return refuse(http.StatusConflict, "the people who run this site have blocked this workspace: "+reason.String)
	}
	return nil
}
