package app

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"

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
	if len(mail(guest)) != 0 || !strings.Contains(preview, "UTC is cancelled. Tickets no longer get you in.") || !strings.Contains(preview, "[link to their ticket]") {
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
