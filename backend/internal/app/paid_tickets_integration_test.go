package app

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

func TestPaidTicketsNeedAListedWorkspace(t *testing.T) {
	const listed, other = "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222"
	for name, tc := range map[string]struct {
		env    string
		ids    []string
		asking string
		want   bool
	}{
		"production, empty list":  {"production", nil, listed, false},
		"production, listed":      {"production", []string{listed}, listed, true},
		"production, not listed":  {"production", []string{listed}, other, false},
		"development, empty list": {"development", nil, other, true},
		"development, not listed": {"development", []string{listed}, other, false},
	} {
		if got := (Config{AppEnv: tc.env, PaidTicketWorkspaceIDs: tc.ids}).maySellOnPlatformAccount(tc.asking); got != tc.want {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}

	t.Setenv("PAID_TICKET_WORKSPACE_IDS", " "+listed+" ,"+other)
	if got := LoadConfig().PaidTicketWorkspaceIDs; !slices.Equal(got, []string{listed, other}) {
		t.Fatalf("ids = %v", got)
	}
	err := Config{AppEnv: "test", Addr: ":8080", PaidTicketWorkspaceIDs: []string{"my-workspace"}}.Validate()
	if err == nil || !strings.Contains(err.Error(), "PAID_TICKET_WORKSPACE_IDS") {
		t.Fatalf("a name instead of an ID was accepted: %v", err)
	}
}

// A workspace that is not on the list cannot price, publish or sell an event,
// whichever way the price got there.
func TestUnlistedWorkspaceCannotSellPaidTickets(t *testing.T) {
	fx := newLifecycleFixture(t)
	provider := &capacityPaymentProvider{}
	fx.app.payments = provider
	owner := fx.ownerCookie
	events := "/api/workspaces/" + fx.workspaceID + "/events"
	paid := map[string]any{"title": "Paid", "startsAt": "2026-07-01T20:00:00Z", "publicDescription": "Show.", "locationDisplay": "Hall", "ticketAllocation": 5, "pricingMode": "fixed", "ticketPriceCents": 1500, "ticketCurrency": "usd"}

	// Made while the workspace was allowed.
	paidDraft := mustString(t, createEventWithPricing(t, fx, "Paid draft", 5, "fixed", 1500, "usd"), "id")
	onSale := mustString(t, createEventWithPricing(t, fx, "On sale", 5, "fixed", 1500, "usd"), "id")
	onSaleSlug := mustString(t, publishEvent(t, fx, onSale), "publicSlug")
	freeDraft := mustString(t, createEvent(t, fx, "Free", 5), "id")
	template := mustString(t, mustObject(t, postJSON(t, fx.app, owner, "/api/workspaces/"+fx.workspaceID+"/event-templates", map[string]any{"name": "Paid night", "title": "Paid night", "publicDescription": "Show.", "locationDisplay": "Hall", "ticketAllocation": 5, "pricingMode": "fixed", "ticketPriceCents": 1500, "ticketCurrency": "usd"}, http.StatusOK).JSON), "id")
	checkout := "/api/public/events/" + onSaleSlug + "/paid-reservations"
	guest := map[string]any{"email": fx.email("guest")}

	fx.app.config.PaidTicketWorkspaceIDs = []string{"22222222-2222-4222-8222-222222222222"}
	refused := func(reply testResponse) {
		t.Helper()
		if !strings.Contains(reply.Body, paidTicketsOff) {
			t.Fatalf("reply = %s", reply.Body)
		}
	}
	refused(postJSON(t, fx.app, owner, events, paid, http.StatusConflict))
	refused(patchJSON(t, fx.app, owner, "/api/events/"+freeDraft, map[string]any{"pricingMode": "fixed", "ticketPriceCents": 1500}, http.StatusConflict))
	refused(postJSON(t, fx.app, owner, "/api/events/"+freeDraft+"/apply-template", map[string]any{"templateId": template}, http.StatusConflict))
	refused(postJSON(t, fx.app, owner, "/api/events/"+paidDraft+"/publish", map[string]any{}, http.StatusConflict))
	if reply := postJSON(t, fx.app, nil, checkout, guest, http.StatusConflict); !strings.Contains(reply.Body, ticketsNotOnSale) {
		t.Fatalf("reply = %s", reply.Body)
	}
	var tickets int
	if err := fx.app.db.QueryRow(t.Context(), `select count(*) from tickets where event_id = $1`, onSale).Scan(&tickets); err != nil || tickets != 0 {
		t.Fatalf("a refused checkout left %d tickets (%v)", tickets, err)
	}

	// Other edits, and going back to free, still work.
	patchJSON(t, fx.app, owner, "/api/events/"+paidDraft, map[string]any{"locationDisplay": "New hall"}, http.StatusOK)
	patchJSON(t, fx.app, owner, "/api/events/"+paidDraft, map[string]any{"pricingMode": "free", "ticketPriceCents": 0}, http.StatusOK)
	publishEvent(t, fx, paidDraft)

	fx.app.config.PaidTicketWorkspaceIDs = []string{fx.workspaceID}
	postJSON(t, fx.app, owner, events, paid, http.StatusOK)
	postJSON(t, fx.app, nil, checkout, guest, http.StatusOK)
}
