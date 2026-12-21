package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Operator commands must do all their work on the connection that holds the
// transaction. With a pool of one, a second one would never arrive.
func TestOperatorCommandsWithSingleConnection(t *testing.T) {
	fx := newLifecycleFixture(t)
	eventID := mustString(t, createEvent(t, fx, "Single Connection Close", 3), "id")
	publishEvent(t, fx, eventID)

	config := fx.app.db.Config()
	config.MaxConns = 1
	config.MinConns = 0
	pool, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	single := New(fx.app.config, pool)
	send := func(method, path string, body map[string]any) map[string]any {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		raw, _ := json.Marshal(body)
		req := httptest.NewRequestWithContext(ctx, method, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(fx.ownerCookie)
		rec := httptest.NewRecorder()
		single.Handler().ServeHTTP(rec, req)
		var response map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("%s %s = %d %s", method, path, rec.Code, rec.Body)
		}
		return response
	}
	commitments := "/api/workspaces/" + fx.workspaceID + "/commitments"
	created := send(http.MethodPost, commitments, map[string]any{"title": "Book sound"})
	send(http.MethodPatch, commitments+"/"+mustString(t, created, "id"), map[string]any{"status": "done"})
	first := send(http.MethodPost, "/api/events/"+eventID+"/end-of-night", map[string]any{})
	again := send(http.MethodPost, "/api/events/"+eventID+"/end-of-night", map[string]any{})
	if mustString(t, first, "id") != mustString(t, again, "id") {
		t.Fatalf("second end of night made another report: %v, %v", first["id"], again["id"])
	}
}

func TestOperatorCommandChecksPermissionAndRollsBack(t *testing.T) {
	fx := newLifecycleFixture(t)
	const action = "test.operator_command"
	run := func(cookie *http.Cookie, result error) error {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
		req.AddCookie(cookie)
		return fx.app.runOperatorCommand(req, permManageCommitments, inWorkspace(fx.workspaceID), func(tx pgx.Tx, actorID string) error {
			if err := auditTx(t.Context(), tx, actorID, action, "workspace", fx.workspaceID, nil); err != nil {
				return err
			}
			return result
		})
	}
	entries := func() (n int) {
		if err := fx.app.db.QueryRow(t.Context(), `select count(*) from audit_entries where action = $1 and subject_id::text = $2`, action, fx.workspaceID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	var refusal commandRefusal
	if err := run(fx.memberCookie, nil); !errors.As(err, &refusal) || refusal.status != http.StatusForbidden || entries() != 0 {
		t.Fatalf("member command = %v, entries = %d", err, entries())
	}
	failure := errors.New("later step failed")
	if err := run(fx.ownerCookie, failure); !errors.Is(err, failure) || entries() != 0 {
		t.Fatalf("failed command = %v, entries = %d", err, entries())
	}
	if err := run(fx.ownerCookie, nil); err != nil || entries() != 1 {
		t.Fatalf("command = %v, entries = %d", err, entries())
	}
}
