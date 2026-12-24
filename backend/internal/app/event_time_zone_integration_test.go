package app

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestEveryoneIsToldWhereAShowHappens(t *testing.T) {
	r := newRefundFixture(t)
	show := time.Date(2026, 10, 30, 0, 0, 0, 0, time.UTC) // Thursday 29 October, 20:00 in New York.
	r.app.now = func() time.Time { return show.AddDate(0, 0, -30) }
	r.move(r.ownerCookie, show, false, http.StatusOK)
	eventPath, workspacePath := "/api/events/"+r.eventID, "/api/workspaces/"+r.workspaceID
	for _, zone := range []string{"", "Local", "Nowhere/Here", strings.Repeat("a", 65)} {
		patchJSON(t, r.app, r.ownerCookie, eventPath, map[string]any{"timeZone": zone}, http.StatusBadRequest)
	}

	// expect checks the zone in everything that says when the show is.
	expect := func(want any, shown ...any) {
		t.Helper()
		for _, item := range shown {
			if got, ok := mustObject(t, item)["timeZone"]; !ok || got != want {
				t.Fatalf("timeZone = %v, want %v in %v", got, want, item)
			}
		}
	}
	here := func(items any) any {
		t.Helper()
		for _, item := range items.([]any) {
			if shown := mustObject(t, item); shown["id"] == r.eventID || shown["eventId"] == r.eventID {
				return item
			}
		}
		t.Fatalf("the show is not in %v", items)
		return nil
	}
	told := func() []any {
		t.Helper()
		return []any{
			getJSON(t, r.app, r.ownerCookie, eventPath, http.StatusOK).JSON,
			here(getJSON(t, r.app, r.ownerCookie, workspacePath+"/events", http.StatusOK).JSON),
			getJSON(t, r.app, nil, "/api/public/events/"+r.slug, http.StatusOK).JSON,
			mustObject(t, getJSON(t, r.app, nil, "/api/tickets/"+r.code, http.StatusOK).JSON)["show"],
		}
	}
	expect(nil, told()...)

	// The first zone does not move the show, so it may come after the tickets.
	saved := mustObject(t, patchJSON(t, r.app, r.ownerCookie, eventPath, map[string]any{"timeZone": "America/New_York"}, http.StatusOK).JSON)
	if saved["startsAt"] != show.Format(time.RFC3339) {
		t.Fatalf("the zone moved the show: %v", saved)
	}
	expect("America/New_York", told()...)

	// The zone of the event wins over that of the browser that sends the emails.
	email := getJSON(t, r.app, r.ownerCookie, eventPath+"/move-email?timeZone=Asia/Tokyo", http.StatusOK)
	if !strings.Contains(email.Body, "is now on Thursday 29 October 2026 at 20:00 EDT.") {
		t.Fatalf("move email = %s", email.Body)
	}
	memberID, _ := memberIdentity(t, r.lifecycleFixture)
	if _, err := r.app.db.Exec(t.Context(), `
		with shift as (
			insert into event_staffing_items (event_id, title, kind, starts_at, ends_at, assigned_person_id, status, created_by_person_id)
			values ($1, 'Doors', 'shift', $3::timestamptz - interval '1 hour', $3, $2, 'assigned', $2)
		)
		insert into commitments (workspace_id, event_id, title, due_at, owner_person_id, created_by_person_id)
		values ($4, $1, 'Pay the band', $3::timestamptz - interval '3 hours', $2, $2), ($4, null, 'Pay the rent', $3::timestamptz - interval '3 hours', $2, $2)
	`, r.eventID, memberID, show, r.workspaceID); err != nil {
		t.Fatal(err)
	}
	postJSON(t, r.app, r.ownerCookie, workspacePath+"/reminders/sweep", map[string]any{"now": show.Add(-2 * time.Hour).Format(time.RFC3339)}, http.StatusOK)
	for _, want := range []string{
		`Staffing item "Doors" for "Night Market" starts on Thursday 29 October 2026 at 19:00 EDT.`,
		`Commitment "Pay the band" is due on Thursday 29 October 2026 at 17:00 EDT.`,
		`Commitment "Pay the rent" is due on Thursday 29 October 2026 at 21:00 UTC.`,
	} {
		var found bool
		if err := r.app.db.QueryRow(t.Context(), `select exists (select 1 from email_outbox where recipient_email = $1 and body = $2)`, r.email("member"), want).Scan(&found); err != nil || !found {
			t.Fatalf("no reminder says %q: %v", want, err)
		}
	}

	// Next week the clocks have changed, and the show starts at the same time of day.
	postJSON(t, r.app, r.ownerCookie, eventPath+"/end-of-night", map[string]any{}, http.StatusOK)
	expect("America/New_York", here(getJSON(t, r.app, r.ownerCookie, workspacePath+"/archives", http.StatusOK).JSON))
	for range 2 {
		next := postJSON(t, r.app, r.ownerCookie, eventPath+"/archive/seed-draft", map[string]any{}, http.StatusOK).JSON
		expect("America/New_York", next)
		if start := mustObject(t, next)["startsAt"]; start != "2026-11-06T01:00:00Z" {
			t.Fatalf("next show starts at %v, want 20:00 in New York", start)
		}
	}
}

func TestOnlyAnOwnerChangesTheZoneOfAPublishedShow(t *testing.T) {
	r := newRefundFixture(t)
	created := mustObject(t, postJSON(t, r.app, r.ownerCookie, "/api/workspaces/"+r.workspaceID+"/events", map[string]any{
		"title": "Matinee", "startsAt": "2026-07-01T20:00:00Z", "timeZone": "Europe/Berlin", "publicDescription": "Early show.", "locationDisplay": "The Hall", "ticketAllocation": 5,
	}, http.StatusOK).JSON)
	eventPath := "/api/events/" + mustString(t, created, "id")
	expect := func(shown testResponse, zone string) {
		t.Helper()
		if got := mustObject(t, shown.JSON); got["timeZone"] != zone || got["startsAt"] != "2026-07-01T20:00:00Z" {
			t.Fatalf("event = %v, want zone %s", got, zone)
		}
	}
	patch := func(zone string, want int) testResponse {
		t.Helper()
		return patchJSON(t, r.app, r.ownerCookie, eventPath, map[string]any{"timeZone": zone}, want)
	}
	expect(testResponse{JSON: created}, "Europe/Berlin")
	expect(patch("America/Denver", http.StatusOK), "America/Denver")
	slug := mustString(t, publishEvent(t, r.lifecycleFixture, mustString(t, created, "id")), "publicSlug")
	patch("America/Chicago", http.StatusConflict)

	r.app.now = func() time.Time { return time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC) }
	move := func(cookie *http.Cookie, zone string, want int) testResponse {
		t.Helper()
		return postJSON(t, r.app, cookie, eventPath+"/move", map[string]any{"startsAt": "2026-07-01T20:00:00Z", "timeZone": zone}, want)
	}
	move(r.memberCookie, "America/Chicago", http.StatusForbidden)
	move(r.ownerCookie, "Nowhere/Here", http.StatusBadRequest)
	expect(move(r.ownerCookie, "America/Chicago", http.StatusOK), "America/Chicago")
	expect(getJSON(t, r.app, nil, "/api/public/events/"+slug, http.StatusOK), "America/Chicago")
	// Without a zone, a move keeps the one there is.
	expect(postJSON(t, r.app, r.ownerCookie, eventPath+"/move", map[string]any{"startsAt": "2026-07-01T20:00:00Z"}, http.StatusOK), "America/Chicago")

	found := getJSON(t, r.app, nil, "/api/public/events?q=matinee", http.StatusOK)
	if !strings.Contains(found.Body, `"timeZone":"America/Chicago"`) {
		t.Fatalf("Discover = %s", found.Body)
	}
}

func TestHelpersAreToldWhereAShiftHappens(t *testing.T) {
	fx := newClaimFixture(t)
	helper := addClaimParticipant(t, fx, "helper", fx.roleID, "accepted")
	starts := claimClock.Add(48 * time.Hour)
	shiftID := createClaimShift(t, fx, "Doors", starts, starts.Add(2*time.Hour), 1, 1)
	if _, err := fx.app.db.Exec(t.Context(), `
		insert into commitments (workspace_id, event_id, title, due_at, owner_person_id, created_by_person_id)
		values ($1, $2, 'Bring cables', $3, $4, $4)
	`, fx.workspaceID, fx.eventID, starts, helper.personID); err != nil {
		t.Fatal(err)
	}
	for _, zone := range []any{nil, "America/New_York"} {
		if _, err := fx.app.db.Exec(t.Context(), `update events set time_zone = $2 where id = $1`, fx.eventID, zone); err != nil {
			t.Fatal(err)
		}
		claimed := postJSON(t, fx.app, helper.cookie, claimPath(shiftID, "claim"), nil, http.StatusOK).JSON
		listed := getJSON(t, fx.app, helper.cookie, "/api/me/open-shifts", http.StatusOK).JSON.([]any)
		portal := mustObject(t, getJSON(t, fx.app, helper.cookie, "/api/me/participant-portal", http.StatusOK).JSON)
		assignments, commitments := portal["assignments"].([]any), portal["commitments"].([]any)
		if len(listed) != 1 || len(assignments) != 1 || len(commitments) != 1 {
			t.Fatalf("open shifts = %v, portal = %v", listed, portal)
		}
		for _, item := range []any{claimed, listed[0], assignments[0], commitments[0]} {
			if got, ok := mustObject(t, item)["timeZone"]; !ok || got != zone {
				t.Fatalf("timeZone = %v, want %v in %v", got, zone, item)
			}
		}
	}
}
