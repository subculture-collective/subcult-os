package app

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	mailprovider "git.subcult.tv/PatrickFanella/subcult-os/internal/mail"
)

func TestOwnerEmailsEveryoneAboutACancellationOnce(t *testing.T) {
	r := newRefundFixture(t)
	r.app.config.MailDeliveryEnabled, r.app.config.MailFrom = true, "tickets@example.test"
	path := "/api/events/" + r.eventID + "/cancellation-email"
	guest, crew := r.email("guest"), r.email("performer")
	state := func(response testResponse, audience string) map[string]any {
		t.Helper()
		return mustObject(t, mustObject(t, response.JSON)[audience])
	}
	expect := func(audience string, toSend, waiting, sent int, failed ...any) {
		t.Helper()
		got := state(getJSON(t, r.app, r.ownerCookie, path, http.StatusOK), audience)
		if got["toSend"] != float64(toSend) || got["waiting"] != float64(waiting) || got["sent"] != float64(sent) || got["held"] != float64(0) || !reflect.DeepEqual(got["failed"], append([]any{}, failed...)) {
			t.Fatalf("%s = %v", audience, got)
		}
	}
	mail := func(to string) (bodies []string) {
		t.Helper()
		if err := r.app.db.QueryRow(t.Context(), `select coalesce(array_agg(body order by created_at), '{}') from email_outbox where related_type = 'event_cancellation' and recipient_email = $1`, to).Scan(&bodies); err != nil {
			t.Fatal(err)
		}
		return bodies
	}

	// The guest bought a second ticket under the same address, a third person never paid,
	// and a performer was accepted but has no shift yet.
	if _, err := r.app.db.Exec(t.Context(), `
		with own as (
			update tickets set email = $2 where event_id = $1 returning event_id
		), more as (
			insert into tickets (event_id, email, code, payment_status, amount_cents, currency)
			select event_id, v.email, v.code, v.status, 1500, 'usd' from own, (values (upper($2), $5 || 'B', 'refunded'), ($3, $5 || 'C', 'pending')) v(email, code, status)
		), role as (
			insert into event_roles (event_id, name, capacity, created_by_person_id) select own.event_id, 'Performer', 2, e.created_by_person_id from own join events e on e.id = own.event_id returning id, event_id
		)
		insert into event_role_applications (event_id, role_id, applicant_name, applicant_email, status)
		select event_id, id, 'Alex', v.email, v.status from role, (values ($4, 'accepted'), ($3, 'rejected')) v(email, status)
	`, r.eventID, guest, r.email("nobody"), crew, r.code); err != nil {
		t.Fatal(err)
	}

	getJSON(t, r.app, r.ownerCookie, path, http.StatusConflict)
	postJSON(t, r.app, r.ownerCookie, path, map[string]any{}, http.StatusConflict)
	r.cancel(r.ownerCookie, http.StatusOK)
	for cookie, status := range map[*http.Cookie]int{r.memberCookie: http.StatusForbidden, nil: http.StatusUnauthorized} {
		getJSON(t, r.app, cookie, path, status)
		postJSON(t, r.app, cookie, path, map[string]any{}, status)
	}

	// Looking sends nothing.
	expect("guests", 1, 0, 0)
	expect("crew", 1, 0, 0)
	preview := state(getJSON(t, r.app, r.ownerCookie, path, http.StatusOK), "guests")["body"].(string)
	if len(mail(guest)) != 0 || !strings.Contains(preview, "Night Market on Wednesday 1 July 2026 at 20:00 UTC is cancelled. Tickets no longer get you in.") || !strings.Contains(preview, "[link to their ticket]") {
		t.Fatalf("preview = %q", preview)
	}

	for range 2 {
		postJSON(t, r.app, r.ownerCookie, path, map[string]any{}, http.StatusOK)
	}
	expect("guests", 0, 1, 0)
	expect("crew", 0, 1, 0)
	links := r.app.publicTicketURL(r.code) + "\nView your ticket: " + r.app.publicTicketURL(r.code+"B")
	if got := mail(guest); len(got) != 1 || got[0] != strings.Replace(preview, "[link to their ticket]", links, 1) {
		t.Fatalf("guest was sent %q", got)
	}
	if got := mail(crew); len(got) != 1 || !strings.Contains(got[0], "no longer needed") || strings.Contains(got[0], "ticket") || strings.Contains(got[0], "paid") {
		t.Fatalf("crew was sent %q", got)
	}
	if got := mail(r.email("nobody")); len(got) != 0 {
		t.Fatalf("sent %q to someone without a ticket", got)
	}
	if list := getJSON(t, r.app, r.ownerCookie, "/api/events/"+r.eventID+"/notifications", http.StatusOK); strings.Contains(list.Body, guest) {
		t.Fatalf("the notification list names a guest: %s", list.Body)
	}

	// The provider takes one message and refuses the other for good.
	if _, err := r.app.processEmailDeliveries(t.Context(), func(_ context.Context, message mailprovider.Message) (string, error) {
		if message.To == crew {
			return "", &mailprovider.Failure{Code: "invalid"}
		}
		return "provider-" + message.ID, nil
	}, 20); err != nil {
		t.Fatal(err)
	}
	expect("guests", 0, 0, 1)
	expect("crew", 0, 0, 0, crew)

	// It bounced, and someone else turned out to have a ticket. Only they are emailed now, also after closing.
	if _, err := r.app.db.Exec(t.Context(), `
		with bounced as (update email_outbox set feedback_rank = 4 where related_type = 'event_cancellation' and recipient_email = $2)
		update tickets set payment_status = 'free' where event_id = $1 and payment_status = 'pending'
	`, r.eventID, guest); err != nil {
		t.Fatal(err)
	}
	postJSON(t, r.app, r.ownerCookie, "/api/events/"+r.eventID+"/end-of-night", map[string]any{}, http.StatusOK)
	expect("guests", 1, 0, 0, guest)
	postJSON(t, r.app, r.ownerCookie, path, map[string]any{}, http.StatusOK)
	expect("guests", 0, 1, 0, guest)
	if len(mail(guest)) != 1 || len(mail(r.email("nobody"))) != 1 {
		t.Fatal("someone was emailed twice, or not at all")
	}
	var audits, queued int
	if err := r.app.db.QueryRow(t.Context(), `select count(*), sum((metadata->>'queued')::int) from audit_entries where action = 'event.cancellation_emailed'`).Scan(&audits, &queued); err != nil || audits != 2 || queued != 3 {
		t.Fatalf("audited %d requests for %d emails, %v", audits, queued, err)
	}
}

func TestCancellationEmailIsHeldWhileMailIsOff(t *testing.T) {
	r := newRefundFixture(t)
	r.cancel(r.ownerCookie, http.StatusOK)
	sent := mustObject(t, postJSON(t, r.app, r.ownerCookie, "/api/events/"+r.eventID+"/cancellation-email", map[string]any{}, http.StatusOK).JSON)
	if guests := mustObject(t, sent["guests"]); guests["held"] != float64(1) || guests["waiting"] != float64(0) || guests["toSend"] != float64(0) {
		t.Fatalf("guests = %v", guests)
	}
	if crew := mustObject(t, sent["crew"]); crew["toSend"] != float64(0) || crew["held"] != float64(0) {
		t.Fatalf("crew = %v", crew)
	}
}

func TestOwnerEmailsPeopleWhoKnowAnotherDate(t *testing.T) {
	r := newRefundFixture(t)
	r.app.config.MailDeliveryEnabled, r.app.config.MailFrom = true, "tickets@example.test"
	first := time.Date(2026, 7, 1, 20, 0, 0, 0, time.UTC) // createEvent's start.
	r.app.now = func() time.Time { return first.AddDate(0, 0, -3) }
	second, third := time.Date(2026, 11, 7, 1, 0, 0, 0, time.UTC), time.Date(2026, 12, 7, 1, 0, 0, 0, time.UTC)
	path := "/api/events/" + r.eventID + "/move-email?timeZone=America/Chicago"
	guest, late, crew := r.email("buyer"), r.email("late"), r.email("performer")
	const firstText, secondText, thirdText = "Wednesday 1 July 2026 at 15:00 CDT", "Friday 6 November 2026 at 19:00 CST", "Sunday 6 December 2026 at 19:00 CST"
	if _, err := r.app.db.Exec(t.Context(), `
		with role as (
			insert into event_roles (event_id, name, capacity, created_by_person_id) select id, 'Performer', 2, created_by_person_id from events where id = $1 returning id, event_id
		)
		insert into event_role_applications (event_id, role_id, applicant_name, applicant_email, status) select event_id, id, 'Alex', $2, 'accepted' from role
	`, r.eventID, crew); err != nil {
		t.Fatal(err)
	}
	expect := func(guests, crew float64) (toGuests, toCrew string) {
		t.Helper()
		got := mustObject(t, getJSON(t, r.app, r.ownerCookie, path, http.StatusOK).JSON)
		g, c := mustObject(t, got["guests"]), mustObject(t, got["crew"])
		if g["toSend"] != guests || c["toSend"] != crew {
			t.Fatalf("to send = %v, want %v guests and %v crew", got, guests, crew)
		}
		return g["body"].(string), c["body"].(string)
	}
	send := func() {
		t.Helper()
		for range 2 {
			postJSON(t, r.app, r.ownerCookie, path, map[string]any{}, http.StatusOK)
		}
		expect(0, 0)
	}
	mail := func(to string) (bodies []string) {
		t.Helper()
		if err := r.app.db.QueryRow(t.Context(), `select coalesce(array_agg(body order by created_at), '{}') from email_outbox where related_type = 'event_move' and recipient_email = $1`, to).Scan(&bodies); err != nil {
			t.Fatal(err)
		}
		return bodies
	}

	expect(0, 0)
	for cookie, status := range map[*http.Cookie]int{r.memberCookie: http.StatusForbidden, nil: http.StatusUnauthorized} {
		getJSON(t, r.app, cookie, path, status)
		postJSON(t, r.app, cookie, path, map[string]any{}, status)
	}
	getJSON(t, r.app, r.ownerCookie, "/api/events/"+r.eventID+"/move-email?timeZone=Nowhere", http.StatusBadRequest)

	// Nobody was told of a move that was undone.
	r.move(r.ownerCookie, second, false, http.StatusOK)
	r.move(r.ownerCookie, first, false, http.StatusOK)
	expect(0, 0)

	r.move(r.ownerCookie, second, false, http.StatusOK)
	toGuests, toCrew := expect(1, 1)
	moved := "Night Market has moved. It was planned for " + firstText + ", and is now on " + secondText + "."
	if !strings.HasPrefix(toGuests, moved+" Your ticket is still valid.") || !strings.Contains(toGuests, "full refund") || !strings.HasPrefix(toCrew, moved) || strings.Contains(toCrew, "ticket") {
		t.Fatalf("guests read %q, crew read %q", toGuests, toCrew)
	}
	send()
	if got := mail(guest); len(got) != 1 || got[0] != strings.Replace(toGuests, "[link to their ticket]", r.app.publicTicketURL(r.code), 1) {
		t.Fatalf("guest was sent %q", got)
	}
	if got := mail(crew); len(got) != 1 || got[0] != toCrew {
		t.Fatalf("crew was sent %q", got)
	}

	// Someone who gets a ticket now knows the date already, until it changes again.
	patchJSON(t, r.app, r.ownerCookie, "/api/events/"+r.eventID, map[string]any{"ticketAllocation": 2}, http.StatusOK)
	buyLate := func() {
		t.Helper()
		id, _ := insertPendingStripeTicket(t, r.lifecycleFixture, r.eventID, late, "Late Guest", testStripeSessionID(t, "cs_late"))
		if _, err := r.app.db.Exec(t.Context(), `update tickets set payment_status = 'paid', paid_at = now() where id = $1`, id); err != nil {
			t.Fatal(err)
		}
	}
	r.move(r.ownerCookie, third, false, http.StatusOK)
	buyLate()
	expect(1, 1)
	r.move(r.ownerCookie, second, false, http.StatusOK)
	if toGuests, _ = expect(1, 0); !strings.Contains(toGuests, "planned for "+thirdText+", and is now on "+secondText) {
		t.Fatalf("a guest who knew the date in between reads %q", toGuests)
	}
	send()
	if len(mail(guest)) != 1 || len(mail(late)) != 1 {
		t.Fatal("someone who knew the date was emailed again, or the late guest was not")
	}
	r.move(r.ownerCookie, first, false, http.StatusOK)
	expect(2, 1)
	send()
	if got := mail(guest); len(got) != 2 || !strings.Contains(got[1], "planned for "+secondText+", and is now on "+firstText) {
		t.Fatalf("guest was sent %q", got)
	}
	if list := getJSON(t, r.app, r.ownerCookie, "/api/events/"+r.eventID+"/notifications", http.StatusOK); strings.Contains(list.Body, guest) {
		t.Fatalf("the notification list names a guest: %s", list.Body)
	}
	var audits, queued int
	if err := r.app.db.QueryRow(t.Context(), `select count(*), sum((metadata->>'queued')::int) from audit_entries where action = 'event.move_emailed'`).Scan(&audits, &queued); err != nil || audits != 3 || queued != 6 {
		t.Fatalf("audited %d requests for %d emails, %v", audits, queued, err)
	}

	// Nobody is told once the show has started or is cancelled.
	r.move(r.ownerCookie, second, false, http.StatusOK)
	expect(2, 1)
	r.app.now = func() time.Time { return second }
	expect(0, 0)
	r.cancel(r.ownerCookie, http.StatusOK)
	getJSON(t, r.app, r.ownerCookie, path, http.StatusConflict)
}

func TestOwnerEmailsPeopleAboutAPostponementAndTheDateAfterIt(t *testing.T) {
	r := newRefundFixture(t)
	r.app.config.MailDeliveryEnabled, r.app.config.MailFrom = true, "tickets@example.test"
	planned := time.Date(2026, 7, 1, 20, 0, 0, 0, time.UTC) // createEvent's start.
	r.app.now = func() time.Time { return planned.AddDate(0, 0, -3) }
	next := time.Date(2026, 11, 7, 1, 0, 0, 0, time.UTC)
	const plannedText, nextText = "Wednesday 1 July 2026 at 15:00 CDT", "Friday 6 November 2026 at 19:00 CST"
	guest, late, crew := r.email("buyer"), r.email("late"), r.email("performer")
	if _, err := r.app.db.Exec(t.Context(), `
		with role as (
			insert into event_roles (event_id, name, capacity, created_by_person_id) select id, 'Performer', 2, created_by_person_id from events where id = $1 returning id, event_id
		)
		insert into event_role_applications (event_id, role_id, applicant_name, applicant_email, status) select event_id, id, 'Alex', $2, 'accepted' from role
	`, r.eventID, crew); err != nil {
		t.Fatal(err)
	}
	path := func(about string) string {
		return "/api/events/" + r.eventID + "/" + about + "-email?timeZone=America/Chicago"
	}
	expect := func(about string, guests, crew float64) (toGuests, toCrew string) {
		t.Helper()
		got := mustObject(t, getJSON(t, r.app, r.ownerCookie, path(about), http.StatusOK).JSON)
		g, c := mustObject(t, got["guests"]), mustObject(t, got["crew"])
		if g["toSend"] != guests || c["toSend"] != crew {
			t.Fatalf("to send about the %s = %v, want %v guests and %v crew", about, got, guests, crew)
		}
		return g["body"].(string), c["body"].(string)
	}
	send := func(about string) {
		t.Helper()
		for range 2 {
			postJSON(t, r.app, r.ownerCookie, path(about), map[string]any{}, http.StatusOK)
		}
		expect(about, 0, 0)
	}
	mail := func(to string) (bodies []string) {
		t.Helper()
		if err := r.app.db.QueryRow(t.Context(), `
			select coalesce(array_agg(body order by created_at), '{}') from email_outbox where related_type in ('event_postponement', 'event_move') and recipient_email = $1
		`, to).Scan(&bodies); err != nil {
			t.Fatal(err)
		}
		return bodies
	}

	getJSON(t, r.app, r.ownerCookie, path("postponement"), http.StatusConflict)
	r.postpone(r.ownerCookie, http.StatusOK)
	for cookie, status := range map[*http.Cookie]int{r.memberCookie: http.StatusForbidden, nil: http.StatusUnauthorized} {
		getJSON(t, r.app, cookie, path("postponement"), status)
		postJSON(t, r.app, cookie, path("postponement"), map[string]any{}, status)
	}
	getJSON(t, r.app, r.ownerCookie, path("move"), http.StatusConflict)
	toGuests, toCrew := expect("postponement", 1, 1)
	postponed := "Night Market is postponed. It was planned for " + plannedText + ", and there is no new date yet."
	if !strings.HasPrefix(toGuests, postponed+" Your ticket stays valid for the new date.") || !strings.Contains(toGuests, "full refund") || !strings.HasPrefix(toCrew, postponed) || strings.Contains(toCrew, "ticket") {
		t.Fatalf("guests read %q, crew read %q", toGuests, toCrew)
	}
	send("postponement")
	if got := mail(guest); len(got) != 1 || got[0] != strings.Replace(toGuests, "[link to their ticket]", r.app.publicTicketURL(r.code), 1) {
		t.Fatalf("guest was sent %q", got)
	}
	if list := getJSON(t, r.app, r.ownerCookie, "/api/events/"+r.eventID+"/notifications", http.StatusOK); strings.Contains(list.Body, guest) {
		t.Fatalf("the notification list names a guest: %s", list.Body)
	}

	// They were told that there is no date, so they are told of one, also when it is the old one.
	r.move(r.ownerCookie, planned, false, http.StatusOK)
	toGuests, toCrew = expect("move", 1, 1)
	backOn := "Night Market was postponed, and is now on " + plannedText + "."
	if !strings.HasPrefix(toGuests, backOn+" Your ticket is still valid.") || !strings.HasPrefix(toCrew, backOn) {
		t.Fatalf("guests read %q, crew read %q", toGuests, toCrew)
	}
	send("move")
	// Changing only the end is no news, and does not hide what became of those emails.
	end := planned.Add(5 * time.Hour).Format(time.RFC3339)
	postJSON(t, r.app, r.ownerCookie, "/api/events/"+r.eventID+"/move", map[string]any{"startsAt": planned.Format(time.RFC3339), "endsAt": end}, http.StatusOK)
	expect("move", 0, 0)
	if got := mustObject(t, mustObject(t, getJSON(t, r.app, r.ownerCookie, path("move"), http.StatusOK).JSON)["guests"]); got["waiting"] != float64(1) {
		t.Fatalf("after changing the end, guests = %v", got)
	}

	// Another postponement is news again. Here nobody is emailed about it.
	r.postpone(r.ownerCookie, http.StatusOK)
	expect("postponement", 1, 1)
	r.move(r.ownerCookie, next, false, http.StatusOK)
	patchJSON(t, r.app, r.ownerCookie, "/api/events/"+r.eventID, map[string]any{"ticketAllocation": 2}, http.StatusOK)
	id, _ := insertPendingStripeTicket(t, r.lifecycleFixture, r.eventID, late, "Late Guest", testStripeSessionID(t, "cs_late"))
	if _, err := r.app.db.Exec(t.Context(), `update tickets set payment_status = 'paid', paid_at = now() where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if toGuests, _ = expect("move", 1, 1); !strings.HasPrefix(toGuests, "Night Market was postponed, and is now on "+nextText+".") {
		t.Fatalf("guests read %q", toGuests)
	}

	// The show moves before they are told, so the preview covers both kinds of guest.
	r.move(r.ownerCookie, planned, false, http.StatusOK)
	if toGuests, _ = expect("move", 2, 1); !strings.HasPrefix(toGuests, "Night Market [was postponed, or was planned for the date they know], and is now on "+plannedText+".") {
		t.Fatalf("guests read %q", toGuests)
	}
	send("move")
	if got := mail(guest); len(got) != 3 || !strings.HasPrefix(got[2], backOn) {
		t.Fatalf("guest was sent %q", got)
	}
	if got := mail(late); len(got) != 1 || !strings.HasPrefix(got[0], "Night Market has moved. It was planned for "+nextText+", and is now on "+plannedText+".") {
		t.Fatalf("late guest was sent %q", got)
	}
	var queued int
	if err := r.app.db.QueryRow(t.Context(), `select sum((metadata->>'queued')::int) from audit_entries where action = 'event.postponement_emailed'`).Scan(&queued); err != nil || queued != 2 {
		t.Fatalf("audited %d emails about the postponement, %v", queued, err)
	}
}
