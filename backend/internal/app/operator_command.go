package app

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
)

// commandRefusal is a refusal the client should see.
type commandRefusal struct {
	status  int
	message string
}

func (e commandRefusal) Error() string { return e.message }

func refuse(status int, message string) error { return commandRefusal{status, message} }

// writeCommandError answers with the refusal, or with fallback when err is an
// internal failure.
func writeCommandError(w http.ResponseWriter, err error, fallback string) {
	var refusal commandRefusal
	if errors.As(err, &refusal) {
		writeError(w, refusal.status, refusal.message)
		return
	}
	writeError(w, http.StatusInternalServerError, fallback)
}

// runOperatorCommand runs one change by a workspace operator in one
// transaction. find names the workspace, and may lock the row that belongs to
// it. The caller must hold permission there. work then makes the change. Any
// error rolls everything back; report it with writeCommandError, and answer the
// request only after this returns nil, because the commit can fail.
//
// Use tx for every query in find and work. A second pooled connection would
// make requests wait for each other under load.
func (a *App) runOperatorCommand(r *http.Request, permission string, find func(tx pgx.Tx) (workspaceID string, err error), work func(tx pgx.Tx, actorID string) error) error {
	return pgx.BeginFunc(r.Context(), a.db, func(tx pgx.Tx) error {
		workspaceID, err := find(tx)
		if err != nil {
			return err
		}
		actorID, ok := a.requirePermissionWith(r, tx, workspaceID, permission)
		if !ok {
			return refuse(http.StatusForbidden, "forbidden")
		}
		return work(tx, actorID)
	})
}

// inWorkspace is the find step of a command whose path names the workspace.
func inWorkspace(workspaceID string) func(pgx.Tx) (string, error) {
	return func(pgx.Tx) (string, error) { return workspaceID, nil }
}
