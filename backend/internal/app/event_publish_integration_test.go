package app

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// waitForEventLockers waits until want requests are blocked on an event
// row. It matches the start of the query because pg_stat_activity keeps only
// the first 1,024 bytes.
func waitForEventLockers(t *testing.T, fx lifecycleFixture, want int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var waiting int
		if err := fx.app.db.QueryRow(t.Context(), `
			select count(*) from pg_stat_activity
			where datname = current_database() and wait_event_type = 'Lock'
			  and (query like '%select e.id, e.workspace_id, e.title%' or query like '%update events%')
		`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting >= want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %d requests to block on the event row", want)
}

func publishAsync(fx lifecycleFixture, eventID string) <-chan ticketCapacityResponse {
	done := make(chan ticketCapacityResponse, 1)
	go func() {
		done <- requestTicketCapacityReservation(fx.app, fx.ownerCookie, "/api/events/"+eventID+"/publish", map[string]any{})
	}()
	return done
}

func TestPublishWaitingOnTheRowDoesNotReopenAClosedEvent(t *testing.T) {
	fx := newLifecycleFixture(t)
	eventID := mustString(t, createEvent(t, fx, "Late publish", 5), "id")
	tx, err := fx.app.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	if _, err := tx.Exec(t.Context(), `select id from events where id = $1 for update`, eventID); err != nil {
		t.Fatal(err)
	}
	done := publishAsync(fx, eventID)
	waitForEventLockers(t, fx, 1)
	// What another device's publish and end of night leave behind.
	if _, err := tx.Exec(t.Context(), `update events set status = 'end_of_night', public_slug = id::text, published_at = now(), ended_at = now() where id = $1`, eventID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if response := <-done; response.status != http.StatusConflict || !strings.Contains(response.body, "closed") {
		t.Fatalf("late publish = %d %s", response.status, response.body)
	}
	var status string
	if err := fx.app.db.QueryRow(t.Context(), `select status from events where id = $1`, eventID).Scan(&status); err != nil || status != eventStatusEndOfNight {
		t.Fatalf("status = %q, err = %v", status, err)
	}
}

func TestConcurrentPublishesLeaveOnePublication(t *testing.T) {
	fx := newLifecycleFixture(t)
	eventID := mustString(t, createEvent(t, fx, "Double publish", 5), "id")
	tx, err := fx.app.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	if _, err := tx.Exec(t.Context(), `select id from events where id = $1 for update`, eventID); err != nil {
		t.Fatal(err)
	}
	first, second := publishAsync(fx, eventID), publishAsync(fx, eventID)
	waitForEventLockers(t, fx, 2)
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	counts := map[int]int{(<-first).status: 1}
	counts[(<-second).status]++
	if counts[http.StatusOK] != 1 || counts[http.StatusConflict] != 1 {
		t.Fatalf("publish responses = %v", counts)
	}
	var status, slug string
	var audits int
	if err := fx.app.db.QueryRow(t.Context(), `
		select status, public_slug, (select count(*) from audit_entries where action = 'event.published' and subject_id::text = events.id::text)
		from events where id = $1
	`, eventID).Scan(&status, &slug, &audits); err != nil {
		t.Fatal(err)
	}
	if status != eventStatusPublished || slug == "" || audits != 1 {
		t.Fatalf("status = %q, slug = %q, audits = %d", status, slug, audits)
	}
}
