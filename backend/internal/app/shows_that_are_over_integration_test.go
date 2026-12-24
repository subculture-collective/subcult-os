package app

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// A show that nobody closed stops selling at its end, or half a day after its start.
func TestAShowThatIsOverSellsNoTickets(t *testing.T) {
	fx := newLifecycleFixture(t)
	provider := &countingCheckoutProvider{response: checkoutSessionResponse{ID: testStripeSessionID(t, "cs_over"), URL: "https://checkout.example/over"}}
	fx.app.payments = provider
	starts := time.Date(2026, 7, 1, 20, 0, 0, 0, time.UTC) // createEvent's start.
	at := func(hours time.Duration) { fx.app.now = func() time.Time { return starts.Add(hours * time.Hour) } }
	published := func(title, mode string, cents int, ends map[string]any) (string, string) {
		id := mustString(t, createEventWithPricing(t, fx, title, 10, mode, cents, "usd"), "id")
		if ends != nil {
			patchJSON(t, fx.app, fx.ownerCookie, "/api/events/"+id, ends, http.StatusOK)
		}
		return id, "/api/public/events/" + mustString(t, publishEvent(t, fx, id), "publicSlug")
	}
	freeID, free := published("Without an end", "free", 0, nil)
	paidID, paid := published("Ends at two", "fixed", 1500, map[string]any{"endsAt": "2026-07-02T02:00:00Z"})
	role := mustString(t, postJSON(t, fx.app, fx.ownerCookie, "/api/events/"+freeID+"/roles", map[string]any{"name": "Crew", "description": "Any help welcome.", "capacity": 0, "public": true}, http.StatusOK).JSON, "id")

	guest := map[string]any{"email": fx.email("guest")}
	started := map[string]any{"email": fx.email("buyer"), "purchaseIntentKey": uuid.NewString()}
	page := func(path, status string, remaining float64) {
		t.Helper()
		shown := mustObject(t, getJSON(t, fx.app, nil, path, http.StatusOK).JSON)
		if shown["status"] != status || shown["remainingTickets"] != remaining || shown["isFull"] != (status == "over") {
			t.Fatalf("page = %v, want %s with %v tickets", shown, status, remaining)
		}
	}
	listed := func(want ...string) {
		t.Helper()
		found := getJSON(t, fx.app, nil, "/api/public/events", http.StatusOK)
		if len(found.JSON.([]any)) != len(want) {
			t.Fatalf("discover lists %s, want %v", found.Body, want)
		}
		for _, id := range want {
			if !strings.Contains(found.Body, id) {
				t.Fatalf("discover lists %s, want %v", found.Body, want)
			}
		}
	}
	over := func(path string, body map[string]any) {
		t.Helper()
		if refused := postJSON(t, fx.app, nil, path, body, http.StatusConflict); !strings.Contains(refused.Body, "this show is over") {
			t.Fatalf("reply = %s", refused.Body)
		}
	}

	at(5) // Both are on.
	listed(freeID, paidID)
	code := mustString(t, postJSON(t, fx.app, nil, free+"/reservations", guest, http.StatusOK).JSON, "code")
	first := postJSON(t, fx.app, nil, paid+"/paid-reservations", started, http.StatusOK)
	page(free, "published", 9)
	page(paid, "published", 9)

	at(6) // One has ended.
	listed(freeID)
	page(free, "published", 9)
	page(paid, "over", 0)
	over(paid+"/paid-reservations", guest)
	if again := postJSON(t, fx.app, nil, paid+"/paid-reservations", started, http.StatusOK); mustString(t, again.JSON, "ticketId") != mustString(t, first.JSON, "ticketId") || provider.calls != 1 {
		t.Fatalf("a purchase from before the end = %s after %d checkouts", again.Body, provider.calls)
	}

	at(12) // So has the other.
	listed()
	page(free, "over", 0)
	over(free+"/reservations", guest)
	getJSON(t, fx.app, nil, free+"/roles", http.StatusNotFound)
	postJSON(t, fx.app, nil, free+"/role-applications", map[string]any{"roleId": role, "applicantName": "Alex", "applicantEmail": fx.email("alex")}, http.StatusNotFound)

	// Late guests still get in, and lost tickets still arrive.
	postJSON(t, fx.app, fx.ownerCookie, "/api/events/"+freeID+"/door/check-ins", map[string]any{"code": code}, http.StatusOK)
	postJSON(t, fx.app, nil, free+"/ticket-emails", guest, http.StatusAccepted)
	var emails int
	if err := fx.app.db.QueryRow(t.Context(), `select count(*) from email_outbox where recipient_email = $1`, fx.email("guest")).Scan(&emails); err != nil || emails != 2 {
		t.Fatalf("emails to the guest = %d (%v), want the ticket twice", emails, err)
	}

	// A new date puts it back on sale.
	postJSON(t, fx.app, fx.ownerCookie, "/api/events/"+paidID+"/move", map[string]any{"startsAt": "2026-08-01T20:00:00Z", "timeZone": "America/Chicago"}, http.StatusOK)
	listed(paidID)
	page(paid, "published", 9)
}
