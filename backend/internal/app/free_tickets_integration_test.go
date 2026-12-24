package app

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestOneAddressHoldsOnlySoManyTickets(t *testing.T) {
	fx := newLifecycleFixture(t)
	eventID := mustString(t, createEvent(t, fx, "Free Show", 60), "id")
	path := "/api/public/events/" + mustString(t, publishEvent(t, fx, eventID), "publicSlug") + "/reservations"
	for range maxTicketsPerAddress {
		postJSON(t, fx.app, nil, path, map[string]any{"email": fx.email("one")}, http.StatusOK)
	}
	refused := postJSON(t, fx.app, nil, path, map[string]any{"email": strings.ToUpper(fx.email("one"))}, http.StatusConflict)
	if !strings.Contains(refused.Body, "already got 10 tickets") {
		t.Fatal(refused.Body)
	}
	postJSON(t, fx.app, nil, path, map[string]any{"email": fx.email("two")}, http.StatusOK)
}

func TestTicketNeedsAGuestOfNormalSize(t *testing.T) {
	fx := newLifecycleFixture(t)
	eventID := mustString(t, createEvent(t, fx, "Free Show", 60), "id")
	path := "/api/public/events/" + mustString(t, publishEvent(t, fx, eventID), "publicSlug") + "/reservations"
	for name, guest := range map[string]map[string]any{
		"long name":     {"email": fx.email("one"), "displayName": strings.Repeat("a", maxDisplayNameBytes+1)},
		"long address":  {"email": strings.Repeat("a", maxEmailBytes) + "@example.test"},
		"two addresses": {"email": "one@example.test, two@example.test"},
		"a full line":   {"email": "Someone <one@example.test>"},
		"no address":    {"email": "@"},
	} {
		if reply := postJSON(t, fx.app, nil, path, guest, http.StatusBadRequest); reply.JSON == nil {
			t.Errorf("%s: %s", name, reply.Body)
		}
	}
}

func TestFreeTicketIsCancelledFromTheEventPage(t *testing.T) {
	fx := newLifecycleFixture(t)
	event := createEvent(t, fx, "Free Show", 1)
	eventID := mustString(t, event, "id")
	public := "/api/public/events/" + mustString(t, publishEvent(t, fx, eventID), "publicSlug") + "/reservations"
	guest := map[string]any{"email": fx.email("guest"), "displayName": "Ana"}
	code := mustString(t, postJSON(t, fx.app, nil, public, guest, http.StatusOK).JSON, "code")
	postJSON(t, fx.app, nil, public, map[string]any{"email": fx.email("next")}, http.StatusConflict) // Full.

	list := "/api/events/" + eventID + "/free-tickets"
	for _, role := range []string{"crew", "door", "finance"} {
		promoteFixtureMember(t, fx, role)
		getJSON(t, fx.app, fx.memberCookie, list, http.StatusForbidden)
	}
	promoteFixtureMember(t, fx, "organizer")
	listed := getJSON(t, fx.app, fx.memberCookie, list, http.StatusOK)
	tickets := listed.JSON.([]any)
	if len(tickets) != 1 || strings.Contains(listed.Body, code) {
		t.Fatalf("free tickets = %s", listed.Body)
	}
	ticket := mustObject(t, tickets[0])
	if ticket["email"] != fx.email("guest") || ticket["displayName"] != "Ana" {
		t.Fatalf("ticket = %v", ticket)
	}
	cancel := list + "/" + mustString(t, ticket, "id") + "/cancel"
	postJSON(t, fx.app, nil, cancel, map[string]any{}, http.StatusUnauthorized)
	for range 2 {
		postJSON(t, fx.app, fx.memberCookie, cancel, map[string]any{}, http.StatusOK)
	}

	var told int
	var body string
	if err := fx.app.db.QueryRow(t.Context(), `select count(*), max(body) from email_outbox where related_type = 'ticket_cancelled' and recipient_email = $1`, fx.email("guest")).Scan(&told, &body); err != nil {
		t.Fatal(err)
	}
	if told != 1 || !strings.Contains(body, "The organizer cancelled your free ticket for Free Show.") {
		t.Fatalf("%d emails, the last says %q", told, body)
	}
	if tickets := getJSON(t, fx.app, fx.ownerCookie, list, http.StatusOK).JSON.([]any); len(tickets) != 0 {
		t.Fatalf("a cancelled ticket is still listed: %v", tickets)
	}
	postJSON(t, fx.app, fx.ownerCookie, "/api/events/"+eventID+"/door/check-ins", map[string]any{"code": code}, http.StatusConflict)
	postJSON(t, fx.app, nil, public, map[string]any{"email": fx.email("next")}, http.StatusOK) // Its place is free again.
}

func TestOnlyAFreeTicketThatNobodyUsedIsCancelled(t *testing.T) {
	fx := newLifecycleFixture(t)
	eventID := mustString(t, createEvent(t, fx, "Free Show", 5), "id")
	publishEvent(t, fx, eventID)
	otherID := mustString(t, createEvent(t, fx, "Another Show", 5), "id")
	refused := func(eventID, ticketID string, want int, why string) {
		t.Helper()
		reply := postJSON(t, fx.app, fx.ownerCookie, "/api/events/"+eventID+"/free-tickets/"+ticketID+"/cancel", map[string]any{}, want)
		if !strings.Contains(reply.Body, why) {
			t.Fatal(reply.Body)
		}
	}
	paid := insertTicketWithPaymentStatus(t, fx, eventID, fx.email("paid"), "Paid", "paid", 1500, "usd")
	refused(eventID, paid, http.StatusConflict, "Refund a paid one")
	came := insertTicketWithPaymentStatus(t, fx, eventID, fx.email("came"), "Came", "free", 0, "usd")
	postJSON(t, fx.app, fx.ownerCookie, "/api/events/"+eventID+"/door/check-ins", map[string]any{"code": ticketCode(t, fx, came)}, http.StatusOK)
	refused(eventID, came, http.StatusConflict, "already checked in")
	late := insertTicketWithPaymentStatus(t, fx, eventID, fx.email("late"), "Late", "free", 0, "usd")
	refused(otherID, late, http.StatusNotFound, "ticket not found")
	refused(eventID, "x", http.StatusNotFound, "ticket not found")
	setCancelled := func(at any) {
		t.Helper()
		if _, err := fx.app.db.Exec(t.Context(), `update events set cancelled_at = $2 where id = $1`, eventID, at); err != nil {
			t.Fatal(err)
		}
	}
	setCancelled(fx.app.currentTime())
	refused(eventID, late, http.StatusConflict, "show is cancelled")
	setCancelled(nil)
	postJSON(t, fx.app, fx.ownerCookie, "/api/events/"+eventID+"/end-of-night", map[string]any{}, http.StatusOK)
	refused(eventID, late, http.StatusConflict, "has closed")
}

func TestGuestGivesAFreeTicketBack(t *testing.T) {
	r := newRefundFixture(t)
	fx := r.lifecycleFixture
	start := time.Date(2026, 7, 1, 20, 0, 0, 0, time.UTC) // createEvent's start.
	fx.app.now = func() time.Time { return start.AddDate(0, 0, -3) }
	eventID := mustString(t, createEvent(t, fx, "Free Show", 2), "id")
	slug := mustString(t, publishEvent(t, fx, eventID), "publicSlug")
	reserve := func(who string, want int) string {
		t.Helper()
		reply := postJSON(t, fx.app, nil, "/api/public/events/"+slug+"/reservations", map[string]any{"email": fx.email(who)}, want)
		if want != http.StatusOK {
			return ""
		}
		return mustString(t, reply.JSON, "code")
	}
	giveBack := func(code string, want int) testResponse {
		t.Helper()
		return postJSON(t, fx.app, nil, "/api/tickets/"+code+"/give-back", map[string]any{}, want)
	}
	lastEmail := func(who string) string {
		t.Helper()
		var body string
		if err := fx.app.db.QueryRow(t.Context(), `select coalesce(max(body), '') from email_outbox where related_type = 'ticket_cancelled' and recipient_email = $1`, fx.email(who)).Scan(&body); err != nil {
			t.Fatal(err)
		}
		return body
	}

	kept, given := reserve("kept", http.StatusOK), reserve("given", http.StatusOK)
	reserve("next", http.StatusConflict) // Full.
	for range 2 {
		if ticket := mustObject(t, giveBack(given, http.StatusOK).JSON); ticket["paymentStatus"] != "cancelled" || ticket["code"] != given {
			t.Fatalf("ticket = %v", ticket)
		}
	}
	if body := lastEmail("given"); !strings.Contains(body, "Your free ticket for Free Show was given back") || !strings.HasSuffix(body, fx.app.publicEventURL(slug)) {
		t.Fatalf("email = %q", body)
	}
	var told, logged int
	if err := fx.app.db.QueryRow(t.Context(), `
		select (select count(*) from email_outbox where related_type = 'ticket_cancelled' and recipient_email = $1),
		       (select count(*) from audit_entries a join tickets t on t.id::text = a.subject_id::text where t.code = $2 and a.action = 'ticket.given_back' and a.actor_person_id is null)
	`, fx.email("given"), given).Scan(&told, &logged); err != nil {
		t.Fatal(err)
	}
	if told != 1 || logged != 1 {
		t.Fatalf("emails = %d, audit entries = %d", told, logged)
	}
	next := reserve("next", http.StatusOK) // The place is free again.

	giveBack("nothing", http.StatusNotFound)
	if refused := giveBack(r.code, http.StatusConflict); !strings.Contains(refused.Body, "Ask the organizer about a refund.") {
		t.Fatal(refused.Body)
	}
	setStatus := func(status string) {
		t.Helper()
		if _, err := fx.app.db.Exec(t.Context(), `update tickets set status = $2 where code = $1`, next, status); err != nil {
			t.Fatal(err)
		}
	}
	setStatus("checked_in")
	giveBack(next, http.StatusConflict)
	setStatus("reserved")
	fx.app.now = func() time.Time { return start.AddDate(0, 0, 1) }
	giveBack(kept, http.StatusConflict)

	// A postponed show has no new tickets to offer, and its old date does not matter.
	fx.app.now = func() time.Time { return start.AddDate(0, 0, -3) }
	postJSON(t, fx.app, fx.ownerCookie, "/api/events/"+eventID+"/postpone", map[string]any{}, http.StatusOK)
	fx.app.now = func() time.Time { return start.AddDate(0, 0, 1) }
	giveBack(kept, http.StatusOK)
	if body := lastEmail("kept"); !strings.HasSuffix(body, "contact the organizer.") {
		t.Fatalf("email = %q", body)
	}
}

func TestGivingTicketsBackDoesNotAllowMore(t *testing.T) {
	fx := newLifecycleFixture(t)
	fx.app.now = func() time.Time { return time.Date(2026, 6, 28, 20, 0, 0, 0, time.UTC) }
	eventID := mustString(t, createEvent(t, fx, "Free Show", 60), "id")
	path := "/api/public/events/" + mustString(t, publishEvent(t, fx, eventID), "publicSlug") + "/reservations"
	for range maxTicketsPerAddress {
		code := mustString(t, postJSON(t, fx.app, nil, path, map[string]any{"email": fx.email("one")}, http.StatusOK).JSON, "code")
		postJSON(t, fx.app, nil, "/api/tickets/"+code+"/give-back", map[string]any{}, http.StatusOK)
	}
	postJSON(t, fx.app, nil, path, map[string]any{"email": fx.email("one")}, http.StatusConflict)
}
