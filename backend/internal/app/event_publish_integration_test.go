package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// waitForEventLockers waits until want requests are blocked on an event
// row.
func waitForEventLockers(t *testing.T, fx lifecycleFixture, want int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var waiting int
		if err := fx.app.db.QueryRow(t.Context(), `
			select count(*) from pg_stat_activity
			where datname = current_database() and wait_event_type = 'Lock'
			  and query like '%select e.id from events e%for update%'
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

// TestChangesWaitingOnTheRowSeeAClosedEvent closes the event while each change
// waits for the row lock.
func TestChangesWaitingOnTheRowSeeAClosedEvent(t *testing.T) {
	fx := newLifecycleFixture(t)
	fx.app.media = &fakeMediaStorage{url: "https://media.example/late.png"}
	fx.app.mediaErr = nil
	template := requestTicketCapacityReservation(fx.app, fx.ownerCookie, "/api/workspaces/"+fx.workspaceID+"/event-templates", map[string]any{
		"name": "Late", "title": "Late template", "publicDescription": "Late", "locationDisplay": "Late",
		"ticketAllocation": 5, "pricingMode": "free",
	})
	var saved struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(template.body), &saved); err != nil || saved.ID == "" {
		t.Fatalf("create template = %d %s", template.status, template.body)
	}
	request := func(method, path, contentType string, body []byte) *http.Request {
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("Content-Type", contentType)
		return req
	}
	for _, test := range []struct {
		name    string
		request func(eventPath string) *http.Request
		want    string
	}{
		{"publish", func(path string) *http.Request {
			return request(http.MethodPost, path+"/publish", "application/json", []byte(`{}`))
		}, "event is closed"},
		{"edit", func(path string) *http.Request {
			return request(http.MethodPatch, path, "application/json", []byte(`{"publicDescription":"Late edit"}`))
		}, "event is closed"},
		{"image", func(path string) *http.Request {
			return newMultipartUploadRequest(t, path+"/image", "image", "late.png", "image/png", []byte("image"))
		}, "event is closed"},
		{"template", func(path string) *http.Request {
			return request(http.MethodPost, path+"/apply-template", "application/json", []byte(`{"templateId":"`+saved.ID+`"}`))
		}, "event must be draft"},
		// Another request closed it without leaving a report to return.
		{"end of night", func(path string) *http.Request {
			return request(http.MethodPost, path+"/end-of-night", "application/json", []byte(`{}`))
		}, "event is not published"},
	} {
		t.Run(test.name, func(t *testing.T) {
			eventID := mustString(t, createEvent(t, fx, "Waiting "+test.name, 5), "id")
			tx, err := fx.app.db.Begin(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(t.Context()) }()
			if _, err := tx.Exec(t.Context(), `select id from events where id = $1 for update`, eventID); err != nil {
				t.Fatal(err)
			}
			req := test.request("/api/events/" + eventID)
			req.AddCookie(fx.ownerCookie)
			rec := httptest.NewRecorder()
			done := make(chan struct{})
			go func() {
				defer close(done)
				fx.app.Handler().ServeHTTP(rec, req)
			}()
			waitForEventLockers(t, fx, 1)
			// What another device's publish and end of night leave behind.
			if _, err := tx.Exec(t.Context(), `update events set status = 'end_of_night', public_slug = id::text, published_at = now(), ended_at = now() where id = $1`, eventID); err != nil {
				t.Fatal(err)
			}
			if err := tx.Commit(t.Context()); err != nil {
				t.Fatal(err)
			}
			<-done
			if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), test.want) {
				t.Fatalf("late %s = %d %s", test.name, rec.Code, rec.Body)
			}
			var status, title string
			var image *string
			if err := fx.app.db.QueryRow(t.Context(), `select status, title, image_url from events where id = $1`, eventID).Scan(&status, &title, &image); err != nil {
				t.Fatal(err)
			}
			if status != eventStatusEndOfNight || title != "Waiting "+test.name || image != nil {
				t.Fatalf("event after late %s: status = %q, title = %q, image = %v", test.name, status, title, image)
			}
		})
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
