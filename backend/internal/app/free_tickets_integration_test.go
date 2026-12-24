package app

import (
	"net/http"
	"strings"
	"testing"
)

func TestOneAddressHoldsOnlySoManyTickets(t *testing.T) {
	fx := newLifecycleFixture(t)
	eventID := mustString(t, createEvent(t, fx, "Free Show", 60), "id")
	path := "/api/public/events/" + mustString(t, publishEvent(t, fx, eventID), "publicSlug") + "/reservations"
	for range maxTicketsPerAddress {
		postJSON(t, fx.app, nil, path, map[string]any{"email": fx.email("one")}, http.StatusOK)
	}
	refused := postJSON(t, fx.app, nil, path, map[string]any{"email": strings.ToUpper(fx.email("one"))}, http.StatusConflict)
	if !strings.Contains(refused.Body, "already has 10 tickets") {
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
