package app

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func (r refundFixture) postpone(cookie *http.Cookie, want int) testResponse {
	r.t.Helper()
	return postJSON(r.t, r.app, cookie, "/api/events/"+r.eventID+"/postpone", map[string]any{}, want)
}

func TestPostponingAShowKeepsItsTicketsForTheNewDate(t *testing.T) {
	r := newRefundFixture(t)
	event, public := "/api/events/"+r.eventID, "/api/public/events/"+r.slug
	planned := time.Date(2026, 7, 1, 20, 0, 0, 0, time.UTC) // createEvent's start.
	r.app.now = func() time.Time { return planned.AddDate(0, 0, -3) }
	listed := func() bool {
		return strings.Contains(getJSON(t, r.app, nil, "/api/public/events", http.StatusOK).Body, r.eventID)
	}
	reminders := func(want float64) {
		t.Helper()
		sweep := postJSON(t, r.app, r.ownerCookie, "/api/workspaces/"+r.workspaceID+"/reminders/sweep", map[string]any{"now": planned.Add(-2 * time.Hour).Format(time.RFC3339)}, http.StatusOK)
		if made := mustObject(t, sweep.JSON)["createdCount"]; made != want {
			t.Fatalf("reminders made = %v, want %v", made, want)
		}
	}
	// Room for one more ticket, so only the postponement can stop a sale.
	patchJSON(t, r.app, r.ownerCookie, event, map[string]any{"ticketAllocation": 2}, http.StatusOK)
	_, token := createDoorLink(t, r.lifecycleFixture, r.eventID, "Front door")
	role := mustString(t, postJSON(t, r.app, r.ownerCookie, event+"/roles", map[string]any{"name": "Crew", "description": "Any help welcome.", "capacity": 0, "public": true}, http.StatusOK).JSON, "id")
	apply := map[string]any{"roleId": role, "applicantName": "Alex", "applicantEmail": r.email("alex")}
	application := mustString(t, postJSON(t, r.app, nil, public+"/role-applications", apply, http.StatusOK).JSON, "id")
	memberID, _ := memberIdentity(t, r.lifecycleFixture)
	if _, err := r.app.db.Exec(t.Context(), `
		insert into event_staffing_items (event_id, title, kind, starts_at, assigned_person_id, status, created_by_person_id)
		values ($1, 'Doors', 'shift', $3::timestamptz - interval '1 hour', $2, 'assigned', $2)
	`, r.eventID, memberID, planned); err != nil {
		t.Fatal(err)
	}

	r.postpone(nil, http.StatusUnauthorized)
	r.postpone(r.memberCookie, http.StatusForbidden)
	for range 2 { // Repeating it changes nothing.
		if postponed := mustObject(t, r.postpone(r.ownerCookie, http.StatusOK).JSON); postponed["status"] != "postponed" || postponed["startsAt"] != planned.Format(time.RFC3339) || postponed["cancelledAt"] != nil {
			t.Fatalf("postponed event = %v", postponed)
		}
	}

	page := mustObject(t, getJSON(t, r.app, nil, public, http.StatusOK).JSON)
	if page["status"] != "postponed" || page["startsAt"] != planned.Format(time.RFC3339) || page["remainingTickets"] != float64(0) || page["isFull"] != true || listed() {
		t.Fatalf("public page = %v, listed=%v", page, listed())
	}
	postJSON(t, r.app, nil, public+"/paid-reservations", map[string]any{"email": r.email("late")}, http.StatusNotFound)
	postJSON(t, r.app, nil, public+"/role-applications", apply, http.StatusNotFound)
	postponed := func(want bool) {
		t.Helper()
		ticket := mustObject(t, getJSON(t, r.app, nil, "/api/tickets/"+r.code, http.StatusOK).JSON)
		if ticket["eventPostponed"] != want || ticket["eventCancelled"] != false || ticket["paymentStatus"] != "paid" {
			t.Fatalf("ticket = %v, want postponed=%v", ticket, want)
		}
		if found := getJSON(t, r.app, r.memberCookie, event+"/door/tickets?query=refund", http.StatusOK).JSON.([]any); len(found) != 1 || mustObject(t, found[0])["admissionEligible"] != !want {
			t.Fatalf("door list = %v, want postponed=%v", found, want)
		}
		portal := getJSON(t, r.app, r.memberCookie, "/api/me/participant-portal", http.StatusOK)
		if strings.Contains(portal.Body, "Night Market (postponed)") != want {
			t.Fatalf("crew schedule = %s, want postponed=%v", portal.Body, want)
		}
	}
	postponed(true)
	reminders(0)
	if door := postJSON(t, r.app, r.memberCookie, event+"/door/check-ins", map[string]any{"code": r.code}, http.StatusConflict); !strings.Contains(door.Body, "postponed") {
		t.Fatalf("door says %s", door.Body)
	}
	assertLinkStatus(t, r.app, r.eventID, token, "check-ins", map[string]any{"code": r.code}, http.StatusForbidden)

	// The organizer can still prepare the show, but only a move gives it a date.
	patchJSON(t, r.app, r.ownerCookie, event, map[string]any{"publicDescription": "The band is ill."}, http.StatusOK)
	patchJSON(t, r.app, r.ownerCookie, event+"/role-applications/"+application, map[string]any{"status": "accepted"}, http.StatusOK)
	for _, refused := range []testResponse{
		patchJSON(t, r.app, r.ownerCookie, event, map[string]any{"startsAt": planned.AddDate(0, 0, 1).Format(time.RFC3339)}, http.StatusConflict),
		postJSON(t, r.app, r.ownerCookie, event+"/publish", map[string]any{}, http.StatusConflict),
		postJSON(t, r.app, r.ownerCookie, event+"/end-of-night", map[string]any{}, http.StatusConflict),
	} {
		if !strings.Contains(refused.Body, "event is postponed") {
			t.Fatalf("refusal says %s", refused.Body)
		}
	}

	// The show can go on after all, at the time that everyone knows.
	r.move(r.ownerCookie, planned, true, http.StatusOK)
	r.expectMovedFrom(r.code, planned, time.Time{}, time.Time{})
	postponed(false)
	reminders(1)
	if !listed() || r.remaining() != 1 {
		t.Fatalf("back on: listed=%v remaining=%d", listed(), r.remaining())
	}
	r.postpone(r.ownerCookie, http.StatusOK)
	next := planned.AddDate(0, 2, 0)
	r.move(r.ownerCookie, next, true, http.StatusOK)
	r.expectMovedFrom(r.code, next, planned, planned)
	r.expect("paid", "", 0)
	postJSON(t, r.app, r.memberCookie, event+"/door/check-ins", map[string]any{"code": r.code}, http.StatusOK)
	if refused := r.postpone(r.ownerCookie, http.StatusConflict); !strings.Contains(refused.Body, "already checked in") {
		t.Fatalf("postponing says %s", refused.Body)
	}

	var postponements, moves int
	if err := r.app.db.QueryRow(t.Context(), `
		select count(*) filter (where action = 'event.postponed'), count(*) filter (where action = 'event.moved' and metadata->>'wasPostponed' = 'true')
		from audit_entries where subject_id = $1
	`, r.eventID).Scan(&postponements, &moves); err != nil || postponements != 2 || moves != 2 {
		t.Fatalf("audit has %d postponements and %d new dates, %v", postponements, moves, err)
	}
}

func TestOnlyAPublishedShowCanBePostponed(t *testing.T) {
	r := newRefundFixture(t)
	draft := mustString(t, createEvent(t, r.lifecycleFixture, "Draft Show", 5), "id")
	postJSON(t, r.app, r.ownerCookie, "/api/events/"+draft+"/postpone", map[string]any{}, http.StatusConflict)

	r.postpone(r.ownerCookie, http.StatusOK)
	r.cancel(r.ownerCookie, http.StatusOK)
	if page := mustObject(t, getJSON(t, r.app, nil, "/api/public/events/"+r.slug, http.StatusOK).JSON); page["status"] != "cancelled" {
		t.Fatalf("public page = %v", page)
	}
	r.postpone(r.ownerCookie, http.StatusConflict)
	postJSON(t, r.app, r.ownerCookie, "/api/events/"+r.eventID+"/end-of-night", map[string]any{}, http.StatusOK)
	r.postpone(r.ownerCookie, http.StatusConflict)
}

func TestPostponingAShowEndsOpenCheckouts(t *testing.T) {
	for _, paid := range []bool{false, true} {
		s := newSettlementFixture(t)
		s.buy(http.StatusOK)
		s.later(false)
		postJSON(t, s.app, s.ownerCookie, "/api/events/"+s.eventID+"/postpone", map[string]any{}, http.StatusOK)
		s.provider.paid = paid // The guest paid just before the checkout ended.
		s.later(false)
		if s.provider.ended != 1 {
			t.Fatalf("checkouts ended = %d", s.provider.ended)
		}
		if !paid {
			s.expect("cancelled", "expired")
			continue
		}
		s.expect("paid", "fulfilled")
		var body string
		if err := s.app.db.QueryRow(t.Context(), `select body from email_outbox where related_type = 'ticket' and recipient_email = $1`, s.email("guest")).Scan(&body); err != nil || !strings.Contains(body, "Holds was postponed while you were paying.") {
			t.Fatalf("email = %q, %v", body, err)
		}
	}
}
