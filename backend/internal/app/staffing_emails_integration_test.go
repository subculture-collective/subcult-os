package app

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// staffingEmails returns a check of the emails about shifts since the last check, as "type address",
// and the newest text of each.
func staffingEmails(t *testing.T, fx claimFixture) (func(step string, want ...string), map[string]string) {
	t.Helper()
	seen := map[string]bool{}
	bodies := map[string]string{}
	return func(step string, want ...string) {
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
	}, bodies
}

func TestPeopleAreToldWhenTheyGetOrLoseAShift(t *testing.T) {
	fx := newClaimFixture(t)
	patchJSON(t, fx.app, fx.ownerCookie, "/api/events/"+fx.eventID, map[string]any{"timeZone": "America/Chicago"}, http.StatusOK)
	ana := addClaimParticipant(t, fx, "ana", fx.roleID, "accepted")
	ben := addClaimParticipant(t, fx, "ben", fx.roleID, "accepted")
	cem := addClaimParticipant(t, fx, "cem", fx.roleID, "")
	starts := claimClock.Add(30 * time.Hour)
	door := createClaimShift(t, fx, "Door", starts, starts.Add(time.Hour), 3, 1)

	told, bodies := staffingEmails(t, fx)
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
	if got, want := bodies["staffing.unassigned "+ana.email], "You are no longer assigned to Door at Shift Claim Event. It is planned for Tuesday 2 June 2026 at 13:00 CDT to 14:00 CDT."; got != want {
		t.Fatalf("body = %q, want %q", got, want)
	}

	claim()
	change(door, map[string]any{"title": "Front door", "status": "cancelled"})
	told("cancelled", "staffing.cancelled "+ana.email, "staffing.cancelled "+ben.email)
	if got, want := bodies["staffing.cancelled "+ana.email], "Door at Shift Claim Event is cancelled. You are no longer needed for it. It was planned for Tuesday 2 June 2026 at 13:00 CDT to 14:00 CDT."; got != want {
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

func TestPeopleAreToldWhenTheirShiftMoves(t *testing.T) {
	fx := newClaimFixture(t)
	patchJSON(t, fx.app, fx.ownerCookie, "/api/events/"+fx.eventID, map[string]any{"timeZone": "America/Chicago"}, http.StatusOK)
	ana := addClaimParticipant(t, fx, "ana", fx.roleID, "accepted")
	ben := addClaimParticipant(t, fx, "ben", fx.roleID, "accepted")
	cem := addClaimParticipant(t, fx, "cem", fx.roleID, "")
	starts := claimClock.Add(30 * time.Hour)
	door := createClaimShift(t, fx, "Door", starts, starts.Add(time.Hour), 3, 1)
	told, bodies := staffingEmails(t, fx)
	change := func(item string, payload map[string]any) {
		t.Helper()
		patchJSON(t, fx.app, fx.ownerCookie, staffingPath(fx, item), payload, http.StatusOK)
	}
	at := func(after time.Duration) string { return claimClock.Add(after).Format(time.RFC3339) }
	reads := func(mail, want string) {
		t.Helper()
		if got := bodies[mail]; got != want {
			t.Fatalf("%s = %q, want %q", mail, got, want)
		}
	}

	postJSON(t, fx.app, ana.cookie, claimPath(door, "claim"), nil, http.StatusOK)
	change(door, map[string]any{"assignedPersonId": ben.personID})
	told("assigned", "staffing.assignment "+ben.email)
	reads("staffing.assignment "+ben.email, "You have been assigned to Door at Shift Claim Event. It is planned for Tuesday 2 June 2026 at 13:00 CDT to 14:00 CDT.")

	change(door, map[string]any{"startsAt": at(32 * time.Hour), "endsAt": at(39 * time.Hour)})
	told("moved", "staffing.moved "+ana.email, "staffing.moved "+ben.email)
	for _, person := range []string{ana.email, ben.email} {
		reads("staffing.moved "+person, "Door at Shift Claim Event is now planned for Tuesday 2 June 2026 at 15:00 CDT to 22:00 CDT. It was planned for Tuesday 2 June 2026 at 13:00 CDT to 14:00 CDT. If you cannot make the new time, tell the organizers.")
	}
	change(door, map[string]any{"title": "Front door", "startsAt": at(32*time.Hour + 20*time.Second), "endsAt": at(39 * time.Hour)})
	told("the same time on the clock")
	change(door, map[string]any{"endsAt": at(42 * time.Hour)})
	told("ends on the next day", "staffing.moved "+ana.email, "staffing.moved "+ben.email)
	reads("staffing.moved "+ana.email, "Front door at Shift Claim Event is now planned for Tuesday 2 June 2026 at 15:00 CDT to Wednesday 3 June 2026 at 01:00 CDT. It was planned for Tuesday 2 June 2026 at 15:00 CDT to 22:00 CDT. If you cannot make the new time, tell the organizers.")

	change(door, map[string]any{"assignedPersonId": cem.personID, "startsAt": at(33 * time.Hour), "endsAt": at(34 * time.Hour)})
	told("moved and given to somebody else", "staffing.assignment "+cem.email, "staffing.moved "+ana.email, "staffing.unassigned "+ben.email)
	reads("staffing.assignment "+cem.email, "You have been assigned to Front door at Shift Claim Event. It is planned for Tuesday 2 June 2026 at 16:00 CDT to 17:00 CDT.")
	reads("staffing.unassigned "+ben.email, "You are no longer assigned to Front door at Shift Claim Event. It is planned for Tuesday 2 June 2026 at 15:00 CDT to Wednesday 3 June 2026 at 01:00 CDT.")

	change(door, map[string]any{"startsAt": at(-2 * time.Hour), "endsAt": at(34 * time.Hour)})
	told("moved to a start in the past")
	change(door, map[string]any{"startsAt": at(33 * time.Hour)})
	told("moved back", "staffing.moved "+ana.email, "staffing.moved "+cem.email)
	change(door, map[string]any{"status": "completed", "startsAt": at(32 * time.Hour)})
	change(door, map[string]any{"startsAt": at(31 * time.Hour)})
	told("moved while completed")

	flyers := mustString(t, postJSON(t, fx.app, fx.ownerCookie, "/api/events/"+fx.eventID+"/staffing", map[string]any{"title": "Flyers", "kind": "task"}, http.StatusOK).JSON, "id")
	change(flyers, map[string]any{"assignedPersonId": ben.personID})
	told("a task without a time", "staffing.assignment "+ben.email)
	reads("staffing.assignment "+ben.email, "You have been assigned to Flyers at Shift Claim Event.")
	change(flyers, map[string]any{"endsAt": at(48 * time.Hour)})
	told("given an end", "staffing.moved "+ben.email)
	reads("staffing.moved "+ben.email, "Flyers at Shift Claim Event is now planned to end on Wednesday 3 June 2026 at 07:00 CDT. If you cannot make the new time, tell the organizers.")
	change(flyers, map[string]any{"clearEndsAt": true})
	told("its time removed", "staffing.moved "+ben.email)
	reads("staffing.moved "+ben.email, "Flyers at Shift Claim Event no longer has a set time. It was planned to end on Wednesday 3 June 2026 at 07:00 CDT.")
}
