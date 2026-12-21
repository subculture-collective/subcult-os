package app

import (
	"net/http"
	"strings"
	"testing"
)

// The three ways to take a ticket refuse in their own words and in this order.
func TestTicketRequestsAreRefusedInTheSameWords(t *testing.T) {
	fx := newLifecycleFixture(t)
	fx.app.payments = &capacityPaymentProvider{}
	published := func(title string, allocation int, mode string, cents int) (string, string) {
		id := mustString(t, createEventWithPricing(t, fx, title, allocation, mode, cents, "usd"), "id")
		return id, mustString(t, publishEvent(t, fx, id), "publicSlug")
	}
	fullFreeID, fullFree := published("Full free", 1, "free", 0)
	fullPaidID, fullPaid := published("Full paid", 1, "fixed", 1500)
	_, openFree := published("Open free", 5, "free", 0)
	openPaidID, openPaid := published("Open paid", 5, "fixed", 1500)
	draftID := mustString(t, createEventWithPricing(t, fx, "Draft", 5, "free", 0, "usd"), "id")
	for _, id := range []string{fullFreeID, fullPaidID} {
		postJSON(t, fx.app, fx.ownerCookie, "/api/events/"+id+"/test-ticket", map[string]any{}, http.StatusOK)
	}

	free := func(slug string) string { return "/api/public/events/" + slug + "/reservations" }
	paid := func(slug string) string { return "/api/public/events/" + slug + "/paid-reservations" }
	test := func(id string) string { return "/api/events/" + id + "/test-ticket" }
	const full, needsCheckout, fixedOnly, missing = "event is full", "paid checkout is required for this event", "paid checkout is only available for fixed-price events", "event not found"
	unknown := "00000000-0000-4000-8000-000000000000"
	for name, tc := range map[string]struct {
		path   string
		cookie *http.Cookie
		status int
		want   string
	}{
		"free, full":                {free(fullFree), nil, 409, full},
		"free, full paid event":     {free(fullPaid), nil, 409, full},
		"free, paid event":          {free(openPaid), nil, 409, needsCheckout},
		"free, no event":            {free("no-such-event"), nil, 404, missing},
		"paid, full":                {paid(fullPaid), nil, 409, full},
		"paid, full free event":     {paid(fullFree), nil, 409, fixedOnly},
		"paid, free event":          {paid(openFree), nil, 409, fixedOnly},
		"paid, no event":            {paid("no-such-event"), nil, 404, missing},
		"test, full":                {test(fullPaidID), fx.ownerCookie, 409, full},
		"test, full, not allowed":   {test(fullPaidID), fx.memberCookie, 403, "forbidden"},
		"test, no event":            {test(unknown), fx.ownerCookie, 404, missing},
		"test, paid event accepted": {test(openPaidID), fx.ownerCookie, 200, `"paymentStatus":"free"`},
		"test, draft accepted":      {test(draftID), fx.ownerCookie, 200, `"amountCents":0`},
	} {
		t.Run(name, func(t *testing.T) {
			reply := postJSON(t, fx.app, tc.cookie, tc.path, map[string]any{"email": "guest@example.test"}, tc.status)
			if !strings.Contains(reply.Body, tc.want) {
				t.Fatalf("reply = %s, want %q", reply.Body, tc.want)
			}
		})
	}
}
