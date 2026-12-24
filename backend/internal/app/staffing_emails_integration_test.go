package app

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestPeopleAreToldWhenTheyGetOrLoseAShift(t *testing.T) {
	fx := newClaimFixture(t)
	patchJSON(t, fx.app, fx.ownerCookie, "/api/events/"+fx.eventID, map[string]any{"timeZone": "America/Chicago"}, http.StatusOK)
	ana := addClaimParticipant(t, fx, "ana", fx.roleID, "accepted")
	ben := addClaimParticipant(t, fx, "ben", fx.roleID, "accepted")
	cem := addClaimParticipant(t, fx, "cem", fx.roleID, "")
	starts := claimClock.Add(30 * time.Hour)
	door := createClaimShift(t, fx, "Door", starts, starts.Add(time.Hour), 3, 1)

	seen := map[string]bool{}
	bodies := map[string]string{}
	told := func(step string, want ...string) {
		t.Helper()
		rows, err := fx.app.db.Query(t.Context(), `
			select n.id::text, n.notification_type || ' ' || n.recipient_email, o.body
			from notification_events n join email_outbox o on o.id = n.email_outbox_id
			where n.related_type = 'event_staffing_item' and n.event_id = $1
			order by n.notification_type, n.recipient_email
		`, fx.eventID)
		if err != nil {
			t.Fatal(err)
		}
		got := []string{}
		var id, mail, body string
		if _, err := pgx.ForEachRow(rows, []any{&id, &mail, &body}, func() error {
			if !seen[id] {
				seen[id], bodies[mail] = true, body
				got = append(got, mail)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("%s: emails = %q, want %q", step, got, want)
		}
	}
	change := func(item string, payload map[string]any) {
		t.Helper()
		patchJSON(t, fx.app, fx.ownerCookie, staffingPath(fx, item), payload, http.StatusOK)
	}
	claim := func() string {
		t.Helper()
		postJSON(t, fx.app, ana.cookie, claimPath(door, "claim"), nil, http.StatusOK)
		return mustString(t, getStaffingItem(t, fx, door)["claims"].([]any)[0], "id")
	}

	claimID := claim()
	told("a person who takes a place")
	change(door, map[string]any{"assignedPersonId": ben.personID})
	told("assigned while places remain", "staffing.assignment "+ben.email)
	change(door, map[string]any{"assignedPersonId": ben.personID})
	told("the same again")
	change(door, map[string]any{"assignedPersonId": cem.personID})
	told("given to somebody else", "staffing.assignment "+cem.email, "staffing.unassigned "+ben.email)
	change(door, map[string]any{"assignedPersonId": ben.personID})
	told("given back", "staffing.assignment "+ben.email, "staffing.unassigned "+cem.email)
	for range 2 {
		doJSON(t, http.MethodDelete, fx.app, fx.ownerCookie, staffingPath(fx, door)+"/claims/"+claimID, nil, http.StatusOK)
	}
	told("removed by the owner", "staffing.unassigned "+ana.email)
	if got, want := bodies["staffing.unassigned "+ana.email], "You are no longer assigned to Door at Shift Claim Event. It is planned for Tuesday 2 June 2026 at 13:00 CDT."; got != want {
		t.Fatalf("body = %q, want %q", got, want)
	}

	claim()
	change(door, map[string]any{"title": "Front door", "status": "cancelled"})
	told("cancelled", "staffing.cancelled "+ana.email, "staffing.cancelled "+ben.email)
	if got, want := bodies["staffing.cancelled "+ana.email], "Door at Shift Claim Event is cancelled. You are no longer needed for it. It was planned for Tuesday 2 June 2026 at 13:00 CDT."; got != want {
		t.Fatalf("body = %q, want %q", got, want)
	}
	change(door, map[string]any{"assignedPersonId": cem.personID})
	told("a change to a cancelled shift")
	change(door, map[string]any{"status": "open"})
	told("opened again", "staffing.assignment "+cem.email)
	change(door, map[string]any{"status": "completed"})
	change(door, map[string]any{"status": "open"})
	told("completed, and opened again")
	change(door, map[string]any{"clearAssignee": true})
	told("cleared", "staffing.unassigned "+cem.email)

	change(door, map[string]any{"assignedPersonId": cem.personID})
	told("assigned", "staffing.assignment "+cem.email)
	fx.app.now = func() time.Time { return starts }
	change(door, map[string]any{"status": "cancelled"})
	told("cancelled after it started")

	flyers := mustString(t, postJSON(t, fx.app, fx.ownerCookie, "/api/events/"+fx.eventID+"/staffing", map[string]any{"title": "Flyers", "kind": "task"}, http.StatusOK).JSON, "id")
	change(flyers, map[string]any{"assignedPersonId": ben.personID})
	change(flyers, map[string]any{"status": "cancelled"})
	told("a task without a time", "staffing.assignment "+ben.email, "staffing.cancelled "+ben.email)
	if got, want := bodies["staffing.cancelled "+ben.email], "Flyers at Shift Claim Event is cancelled. You are no longer needed for it."; got != want {
		t.Fatalf("body = %q, want %q", got, want)
	}
}
