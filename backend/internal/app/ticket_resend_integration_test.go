package app

import (
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/stripe/stripe-go/v85"
)

func TestTicketEmailsSayWhenAndWhere(t *testing.T) {
	fx := newLifecycleFixture(t)
	body := func(ticketID string) (body string) {
		t.Helper()
		if err := fx.app.db.QueryRow(t.Context(), `select body from email_outbox where related_type = 'ticket' and related_id = $1`, ticketID).Scan(&body); err != nil {
			t.Fatal(err)
		}
		return body
	}
	freeID := mustString(t, createEvent(t, fx, "Night Market", 3), "id")
	slug := mustString(t, publishEvent(t, fx, freeID), "publicSlug")
	reserve := func() string {
		t.Helper()
		return body(mustString(t, postJSON(t, fx.app, nil, "/api/public/events/"+slug+"/reservations", map[string]any{"email": fx.email("guest")}, http.StatusOK).JSON, "id"))
	}
	// Without a time zone there is no hour to name; the ticket page shows it in the guest's own.
	if got := reserve(); !strings.HasPrefix(got, "Your ticket for Night Market\n\nWarehouse District\n\nView your ticket: http") {
		t.Fatalf("email without a time zone = %q", got)
	}
	patchJSON(t, fx.app, fx.ownerCookie, "/api/events/"+freeID, map[string]any{"timeZone": "America/Chicago"}, http.StatusOK)
	const details = "\n\nWednesday 1 July 2026 at 15:00 CDT\nWarehouse District\n\nView your ticket: http"
	if got := reserve(); !strings.HasPrefix(got, "Your ticket for Night Market"+details) {
		t.Fatalf("free ticket email = %q", got)
	}

	paidID := mustString(t, createEventWithPricing(t, fx, "Paid Market", 3, "fixed", 1500, "usd"), "id")
	patchJSON(t, fx.app, fx.ownerCookie, "/api/events/"+paidID, map[string]any{"timeZone": "America/Chicago"}, http.StatusOK)
	ticketID, sessionID := insertPendingStripeTicket(t, fx, paidID, fx.email("buyer"), "Buyer", testStripeSessionID(t, "cs_when_and_where"))
	if err := fx.app.processStripeWebhookEvent(t.Context(), stripeCheckoutSessionEvent(t, stripe.EventTypeCheckoutSessionCompleted, testStripeEventID(t, "evt_when_and_where"), sessionID, ticketID, paidID, stripe.CheckoutSessionPaymentStatusPaid, 1500, "usd")); err != nil {
		t.Fatal(err)
	}
	if got := body(ticketID); !strings.HasPrefix(got, "Your ticket for Paid Market"+details) {
		t.Fatalf("paid ticket email = %q", got)
	}
}

func TestLostTicketsAreEmailedToTheirGuestAgain(t *testing.T) {
	fx := newLifecycleFixture(t)
	eventID := mustString(t, createEventWithPricing(t, fx, "Night Market", 3, "free", 0, "usd"), "id")
	slug := mustString(t, publishEvent(t, fx, eventID), "publicSlug")
	guest, stranger := fx.email("guest"), fx.email("stranger")
	reserve := func(email string) string {
		t.Helper()
		return mustString(t, postJSON(t, fx.app, nil, "/api/public/events/"+slug+"/reservations", map[string]any{"email": email, "displayName": "Lost Guest"}, http.StatusOK).JSON, "code")
	}
	first, second, other := reserve(guest), reserve(guest), reserve(stranger)
	path := "/api/public/events/" + slug + "/ticket-emails"
	ask := func(email string) string {
		t.Helper()
		return postJSON(t, fx.app, nil, path, map[string]any{"email": email}, http.StatusAccepted).Body
	}
	sent := func(email string) (bodies []string) {
		t.Helper()
		if err := fx.app.db.QueryRow(t.Context(), `
			select coalesce(array_agg(subject || E'\n' || body order by created_at), '{}') from email_outbox
			where related_type = 'ticket_resend' and related_id = $1 and recipient_email = $2 and purpose = 'transactional'
		`, eventID, email).Scan(&bodies); err != nil {
			t.Fatal(err)
		}
		return bodies
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := fx.app.db.Exec(t.Context(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	minutesPass := func() {
		t.Helper()
		exec(`update email_outbox set created_at = created_at - interval '2 minutes' where related_type = 'ticket_resend' and related_id = $1`, eventID)
	}

	// The show is full, and asking takes no place. Two requests at once send one email.
	known, unknown := ask(" "+strings.ToUpper(guest)+" "), ask(fx.email("nobody"))
	if known != unknown {
		t.Fatalf("the answer tells who has a ticket: %q and %q", known, unknown)
	}
	var both sync.WaitGroup
	for range 2 {
		both.Go(func() { ask(guest) })
	}
	both.Wait()
	bodies := sent(guest)
	if len(bodies) != 1 || len(sent(fx.email("nobody"))) != 0 || len(sent(stranger)) != 0 {
		t.Fatalf("emails = %q", bodies)
	}
	if !strings.HasPrefix(bodies[0], "Your tickets for Night Market\n") || !strings.Contains(bodies[0], "/tickets/"+first+"\n") ||
		!strings.Contains(bodies[0], "/tickets/"+second+"\n") || !strings.Contains(bodies[0], "\n\nWarehouse District\n\n") || strings.Contains(bodies[0], other) || strings.Contains(bodies[0], "cancelled") {
		t.Fatalf("email = %q", bodies[0])
	}
	var tickets int
	if err := fx.app.db.QueryRow(t.Context(), `select count(*) from tickets where event_id = $1`, eventID).Scan(&tickets); err != nil || tickets != 3 {
		t.Fatalf("tickets = %d, %v", tickets, err)
	}

	// Five emails in half an hour, then none until the first is older than that.
	for range 6 {
		minutesPass()
		ask(guest)
	}
	if got := len(sent(guest)); got != maxTicketResends {
		t.Fatalf("emails in half an hour = %d", got)
	}
	exec(`update email_outbox set created_at = created_at - interval '30 minutes' where related_type = 'ticket_resend' and related_id = $1`, eventID)

	// Only usable tickets are sent.
	for _, status := range []string{"pending", "cancelled", "refunded"} {
		exec(`update tickets set payment_status = $2 where code = $1`, second, status)
		ask(guest)
		if bodies := sent(guest); strings.Contains(bodies[len(bodies)-1], second) || !strings.HasPrefix(bodies[len(bodies)-1], "Your ticket for Night Market\n") {
			t.Fatalf("a %s ticket was sent: %q", status, bodies[len(bodies)-1])
		}
		minutesPass()
	}

	for _, off := range [][2]string{{"postpone", "This show is postponed"}, {"cancel", "This show is cancelled"}} {
		postJSON(t, fx.app, fx.ownerCookie, "/api/events/"+eventID+"/"+off[0], map[string]any{}, http.StatusOK)
		ask(guest)
		if bodies := sent(guest); !strings.Contains(bodies[len(bodies)-1], off[1]) {
			t.Fatalf("email after %s = %q", off[0], bodies[len(bodies)-1])
		}
		minutesPass()
	}

	postJSON(t, fx.app, nil, path, map[string]any{"email": "nobody"}, http.StatusBadRequest)
	postJSON(t, fx.app, nil, "/api/public/events/no-such-show/ticket-emails", map[string]any{"email": guest}, http.StatusNotFound)
}
