package app

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func (r refundFixture) move(cookie *http.Cookie, startsAt time.Time, moveShifts bool, want int) testResponse {
	r.t.Helper()
	return postJSON(r.t, r.app, cookie, "/api/events/"+r.eventID+"/move", map[string]any{
		"startsAt": startsAt.Format(time.RFC3339), "endsAt": startsAt.Add(5 * time.Hour).Format(time.RFC3339), "moveShifts": moveShifts,
	}, want)
}

// expectMovedFrom checks the earlier start on the public page and on a ticket. A zero time means none.
func (r refundFixture) expectMovedFrom(code string, startsAt, page, ticket time.Time) {
	r.t.Helper()
	text := func(at time.Time) any {
		if at.IsZero() {
			return nil
		}
		return at.Format(time.RFC3339)
	}
	event := mustObject(r.t, getJSON(r.t, r.app, nil, "/api/public/events/"+r.slug, http.StatusOK).JSON)
	if event["status"] != "published" || event["startsAt"] != text(startsAt) || event["movedFrom"] != text(page) {
		r.t.Fatalf("public page = %v, want %v moved from %v", event, startsAt, page)
	}
	shown := mustObject(r.t, getJSON(r.t, r.app, nil, "/api/tickets/"+code, http.StatusOK).JSON)
	if show := mustObject(r.t, shown["show"]); shown["paymentStatus"] != "paid" || show["startsAt"] != text(startsAt) || show["movedFrom"] != text(ticket) {
		r.t.Fatalf("ticket = %v, want %v moved from %v", shown, startsAt, ticket)
	}
}

func TestMovingAShowKeepsItsTicketsAndSaysWhatChanged(t *testing.T) {
	r := newRefundFixture(t)
	first := time.Date(2026, 7, 1, 20, 0, 0, 0, time.UTC) // createEvent's start.
	r.app.now = func() time.Time { return first.AddDate(0, 0, -3) }
	second := time.Date(2026, 11, 7, 1, 0, 0, 0, time.UTC)
	third := second.AddDate(0, 1, 0)
	memberID, _ := memberIdentity(t, r.lifecycleFixture)
	if _, err := r.app.db.Exec(t.Context(), `
		insert into event_staffing_items (event_id, title, kind, starts_at, ends_at, assigned_person_id, status, created_by_person_id)
		values ($1, 'Doors', 'shift', $3::timestamptz - interval '1 hour', $3::timestamptz + interval '4 hours', $2, 'assigned', $2),
		       ($1, 'Posters', 'task', $3::timestamptz - interval '9 days', null, $2, 'completed', $2),
		       ($1, 'Plan', 'task', null, null, null, 'open', $2)
	`, r.eventID, memberID, first); err != nil {
		t.Fatal(err)
	}
	expectShifts := func(doors time.Time) {
		t.Helper()
		var right bool
		if err := r.app.db.QueryRow(t.Context(), `
			select bool_and(case title
				when 'Doors' then starts_at = $2 and ends_at = $2::timestamptz + interval '5 hours'
				when 'Posters' then starts_at = $3::timestamptz - interval '9 days' and ends_at is null
				else starts_at is null and ends_at is null end)
			from event_staffing_items where event_id = $1
		`, r.eventID, doors, first).Scan(&right); err != nil || !right {
			t.Fatalf("shifts do not start at %v: %v", doors, err)
		}
	}
	reminders := func(showStart time.Time, want float64) {
		t.Helper()
		sweep := postJSON(t, r.app, r.ownerCookie, "/api/workspaces/"+r.workspaceID+"/reminders/sweep", map[string]any{"now": showStart.Add(-2 * time.Hour).Format(time.RFC3339)}, http.StatusOK)
		if made := mustObject(t, sweep.JSON)["createdCount"]; made != want {
			t.Fatalf("reminders made = %v, want %v", made, want)
		}
	}
	reminders(first, 1)
	r.expectMovedFrom(r.code, first, time.Time{}, time.Time{})

	r.move(nil, second, true, http.StatusUnauthorized)
	r.move(r.memberCookie, second, true, http.StatusForbidden)
	moved := mustObject(t, r.move(r.ownerCookie, second, true, http.StatusOK).JSON)
	if moved["status"] != "published" || moved["startsAt"] != second.Format(time.RFC3339) || moved["endsAt"] != second.Add(5*time.Hour).Format(time.RFC3339) {
		t.Fatalf("moved event = %v", moved)
	}
	// A repeated request must not move the shifts twice.
	r.move(r.ownerCookie, second, true, http.StatusOK)
	expectShifts(second.Add(-time.Hour))
	reminders(second, 1)
	reminders(second, 0)
	r.expect("paid", "", 0)
	r.expectMovedFrom(r.code, second, first, first)

	// A guest who comes later only hears about what changes after that.
	patchJSON(t, r.app, r.ownerCookie, "/api/events/"+r.eventID, map[string]any{"ticketAllocation": 2}, http.StatusOK)
	lateID, _ := insertPendingStripeTicket(t, r.lifecycleFixture, r.eventID, r.email("late"), "Late Guest", testStripeSessionID(t, "cs_late"))
	var late string
	if err := r.app.db.QueryRow(t.Context(), `update tickets set payment_status = 'paid', paid_at = now() where id = $1 returning code`, lateID).Scan(&late); err != nil {
		t.Fatal(err)
	}
	r.expectMovedFrom(late, second, first, time.Time{})
	r.move(r.ownerCookie, third, false, http.StatusOK)
	expectShifts(second.Add(-time.Hour))
	r.expectMovedFrom(r.code, third, first, first)
	r.expectMovedFrom(late, third, first, second)
	r.move(r.ownerCookie, second, false, http.StatusOK)
	r.expectMovedFrom(late, second, first, time.Time{})

	var moves, entries int
	if err := r.app.db.QueryRow(t.Context(), `
		select (select count(*) from event_moves where event_id = $1), (select count(*) from audit_entries where action = 'event.moved' and subject_id = $1)
	`, r.eventID).Scan(&moves, &entries); err != nil || moves != 3 || entries != 3 {
		t.Fatalf("moves = %d, audit entries = %d, %v", moves, entries, err)
	}

	postJSON(t, r.app, r.memberCookie, "/api/events/"+r.eventID+"/door/check-ins", map[string]any{"code": late}, http.StatusOK)
	if refused := r.move(r.ownerCookie, third, true, http.StatusConflict); !strings.Contains(refused.Body, "already checked in") {
		t.Fatalf("move says %s", refused.Body)
	}
}

func TestOnlyAPublishedShowCanMove(t *testing.T) {
	fx := newLifecycleFixture(t)
	eventID := mustString(t, createEvent(t, fx, "Draft Show", 5), "id")
	next := fx.app.currentTime().AddDate(0, 0, 7)
	move := func(startsAt, endsAt time.Time, want int) {
		t.Helper()
		postJSON(t, fx.app, fx.ownerCookie, "/api/events/"+eventID+"/move", map[string]any{"startsAt": startsAt.Format(time.RFC3339), "endsAt": endsAt.Format(time.RFC3339)}, want)
	}
	move(next, next.Add(time.Hour), http.StatusConflict)
	publishEvent(t, fx, eventID)
	move(next, next, http.StatusBadRequest)
	move(next.AddDate(0, -1, 0), next, http.StatusBadRequest)
	postJSON(t, fx.app, fx.ownerCookie, "/api/events/"+eventID+"/move", map[string]any{"startsAt": "next week"}, http.StatusBadRequest)
	postJSON(t, fx.app, fx.ownerCookie, "/api/events/"+eventID+"/cancel", map[string]any{}, http.StatusOK)
	move(next, next.Add(time.Hour), http.StatusConflict)
	postJSON(t, fx.app, fx.ownerCookie, "/api/events/"+eventID+"/end-of-night", map[string]any{}, http.StatusOK)
	move(next, next.Add(time.Hour), http.StatusConflict)
}

func TestShiftsMoveWithTheDateOfADraft(t *testing.T) {
	fx := newLifecycleFixture(t)
	fx.app.now = func() time.Time { return claimClock }
	eventID := mustString(t, createEvent(t, fx, "Draft Show", 5), "id")
	memberID, _ := memberIdentity(t, fx)
	first := time.Date(2026, 7, 1, 20, 0, 0, 0, time.UTC) // createEvent's start.
	second := first.AddDate(0, 0, 8)
	if _, err := fx.app.db.Exec(t.Context(), `
		insert into event_staffing_items (event_id, title, kind, starts_at, ends_at, assigned_person_id, status, created_by_person_id)
		select $1, title, kind, $3::timestamptz + starts, $3::timestamptz + ends, holder, status, $2
		from (values ('Doors', 'shift', interval '-1 hour', interval '4 hours', $2::uuid, 'assigned'),
		             ('Load in', 'shift', interval '-5 hours', interval '-1 hour', null, 'open'),
		             ('Posters', 'task', interval '-9 days', null, $2, 'completed'),
		             ('Tent', 'task', interval '-1 day', null, null, 'cancelled'),
		             ('Plan', 'task', null, null, $2, 'assigned')) item(title, kind, starts, ends, holder, status)
	`, eventID, memberID, first); err != nil {
		t.Fatal(err)
	}
	change := func(payload map[string]any, want int) {
		t.Helper()
		patchJSON(t, fx.app, fx.ownerCookie, "/api/events/"+eventID, payload, want)
	}
	expect := func(step string, show time.Time, emails int) {
		t.Helper()
		var right bool
		var sent, moves int
		if err := fx.app.db.QueryRow(t.Context(), `
			select (select bool_and(case title
				when 'Doors' then starts_at = $2::timestamptz - interval '1 hour' and ends_at = $2::timestamptz + interval '4 hours'
				when 'Load in' then starts_at = $2::timestamptz - interval '5 hours' and ends_at = $2::timestamptz - interval '1 hour'
				when 'Posters' then starts_at = $3::timestamptz - interval '9 days' and ends_at is null
				when 'Tent' then starts_at = $3::timestamptz - interval '1 day' and ends_at is null
				else starts_at is null and ends_at is null end) from event_staffing_items where event_id = $1),
			(select count(*) from notification_events where event_id = $1 and notification_type = 'staffing.moved' and recipient_email = $4),
			(select count(*) from event_moves where event_id = $1)
		`, eventID, show, first, fx.email("member")).Scan(&right, &sent, &moves); err != nil || !right || sent != emails || moves != 0 {
			t.Fatalf("%s: shifts right = %t, emails = %d, moves = %d, %v", step, right, sent, moves, err)
		}
	}

	change(map[string]any{"moveShifts": true}, http.StatusBadRequest)
	change(map[string]any{"title": "Renamed Show", "startsAt": first.Format(time.RFC3339), "timeZone": "America/Chicago", "moveShifts": true}, http.StatusOK)
	expect("the same start", first, 0)
	change(map[string]any{"startsAt": second.Format(time.RFC3339), "moveShifts": true}, http.StatusOK)
	expect("moved with the show", second, 1)
	var body string
	if err := fx.app.db.QueryRow(t.Context(), `
		select o.body from notification_events n join email_outbox o on o.id = n.email_outbox_id where n.event_id = $1 and n.notification_type = 'staffing.moved'
	`, eventID).Scan(&body); err != nil || body != "Doors at Renamed Show is now planned for Thursday 9 July 2026 at 14:00 CDT to 19:00 CDT. It was planned for Wednesday 1 July 2026 at 14:00 CDT to 19:00 CDT. If you cannot make the new time, tell the organizers." {
		t.Fatalf("email = %q, %v", body, err)
	}
	change(map[string]any{"startsAt": first.Format(time.RFC3339)}, http.StatusOK)
	expect("left where they are", second, 1)

	_, _, poll := createAvailabilityPoll(t, fx, eventID, false)
	change(map[string]any{"pollOptionId": poll.Options[1].ID, "moveShifts": true}, http.StatusOK)
	chosen, err := time.Parse(time.RFC3339, poll.Options[1].StartsAt)
	if err != nil {
		t.Fatal(err)
	}
	expect("moved with the chosen poll date", second.Add(chosen.Sub(first)), 2)

	var counts []int64
	rows, err := fx.app.db.Query(t.Context(), `select (metadata->>'shiftsMoved')::bigint from audit_entries where action = 'event.updated' and subject_id = $1 order by created_at`, eventID)
	if err != nil {
		t.Fatal(err)
	}
	if counts, err = pgx.CollectRows(rows, pgx.RowTo[int64]); err != nil || !slices.Equal(counts, []int64{0, 2, 0, 2}) {
		t.Fatalf("audit entries say %v moved, %v", counts, err)
	}
}
