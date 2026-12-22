package app

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// The guest keeps the policy that was shown before they paid.
func TestRefundPolicyStaysWithTheTicket(t *testing.T) {
	s := newSettlementFixture(t)
	event := "/api/events/" + s.eventID
	policy := func(note string) string { return refundRules + "\n\nFrom the organizer: " + note }
	public := func(want string) {
		t.Helper()
		if page := mustObject(t, getJSON(t, s.app, nil, "/api/public/events/"+s.slug, http.StatusOK).JSON); page["refundPolicy"] != want {
			t.Fatalf("public policy = %q, want %q", page["refundPolicy"], want)
		}
	}

	public(refundRules)
	saved := mustObject(t, patchJSON(t, s.app, s.ownerCookie, event, map[string]any{"refundNote": " Write to door@example.test. "}, http.StatusOK).JSON)
	if saved["refundNote"] != "Write to door@example.test." || saved["refundPolicy"] != policy("Write to door@example.test.") {
		t.Fatalf("event = %v", saved)
	}
	public(policy("Write to door@example.test."))

	s.buy(http.StatusOK)
	var code string
	if err := s.app.db.QueryRow(t.Context(), `select code from tickets where event_id = $1`, s.eventID).Scan(&code); err != nil {
		t.Fatal(err)
	}
	for _, request := range s.provider.sessions {
		if request.RefundPolicy != policy("Write to door@example.test.") {
			t.Fatalf("shown at checkout: %q", request.RefundPolicy)
		}
	}

	// Tickets exist, so the price is fixed. The note is not, but it only counts from now on.
	patchJSON(t, s.app, s.ownerCookie, event, map[string]any{"refundNote": "No refunds after Friday."}, http.StatusOK)
	public(policy("No refunds after Friday."))
	if ticket := mustObject(t, getJSON(t, s.app, nil, "/api/tickets/"+code, http.StatusOK).JSON); ticket["refundPolicy"] != policy("Write to door@example.test.") {
		t.Fatalf("ticket policy = %q", ticket["refundPolicy"])
	}
	s.provider.paid = true
	s.later(true)
	s.expect("paid", "fulfilled")
	var body string
	if err := s.app.db.QueryRow(t.Context(), `select body from email_outbox where related_type = 'ticket' and recipient_email = $1`, s.email("guest")).Scan(&body); err != nil || !strings.HasSuffix(body, "\n\nRefund policy: "+policy("Write to door@example.test.")) {
		t.Fatalf("email = %q, %v", body, err)
	}
}

func TestOnlyPeopleWhoHandleMoneyChangeTheRefundNote(t *testing.T) {
	fx := newLifecycleFixture(t)
	event := "/api/events/" + mustString(t, createEventWithPricing(t, fx, "Paid", 5, "fixed", 1500, "usd"), "id")
	for role, status := range map[string]int{"organizer": http.StatusForbidden, "finance": http.StatusOK} {
		if _, err := fx.app.db.Exec(t.Context(), `update workspace_members set role = $2 where workspace_id = $1 and role <> 'owner'`, fx.workspaceID, role); err != nil {
			t.Fatal(err)
		}
		patchJSON(t, fx.app, fx.memberCookie, event, map[string]any{"refundNote": "Changed by " + role}, status)
	}
	patchJSON(t, fx.app, fx.ownerCookie, event, map[string]any{"refundNote": strings.Repeat("é", maxRefundNoteLength)}, http.StatusOK)
	patchJSON(t, fx.app, fx.ownerCookie, event, map[string]any{"refundNote": strings.Repeat("é", maxRefundNoteLength+1)}, http.StatusBadRequest)

	// A free event promises nothing about money.
	free := mustObject(t, patchJSON(t, fx.app, fx.ownerCookie, event, map[string]any{"pricingMode": "free", "ticketPriceCents": 0}, http.StatusOK).JSON)
	if free["refundNote"] != "" || free["refundPolicy"] != "" {
		t.Fatalf("free event = %v", free)
	}
}

func TestStripeShowsTheRefundPolicyBesideItsPayButton(t *testing.T) {
	longest := eventRow{PricingMode: "fixed", RefundNote: strings.Repeat("x", maxRefundNoteLength)}.refundPolicy()
	if len(longest) > 1200 {
		t.Fatalf("Stripe takes at most 1200 characters, not %d", len(longest))
	}
	for _, policy := range []string{"", longest} {
		provider := stripeProviderFor(t, func(w http.ResponseWriter, r *http.Request) {
			_ = r.ParseForm()
			// A checkout from before policies were kept must be repeated exactly as it was sent.
			if got := r.Form["custom_text[submit][message]"]; strings.Join(got, "") != policy || (policy == "" && got != nil) {
				t.Errorf("sent %q", got)
			}
			_, _ = fmt.Fprint(w, `{"id":"cs_1","url":"https://checkout.test/cs_1"}`)
		})
		if _, err := provider.CreateCheckoutSession(t.Context(), checkoutSessionRequest{TicketID: "t", EventID: "e", CheckoutAttemptID: "a", ProviderIdempotencyKey: "key", EventTitle: "Show", AmountCents: 1500, Currency: "usd", SuccessURL: "https://x.test/s", CancelURL: "https://x.test/c", RefundPolicy: policy}); err != nil {
			t.Fatal(err)
		}
	}
}
