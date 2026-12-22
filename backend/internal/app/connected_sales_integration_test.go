package app

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stripe/stripe-go/v85"
)

// connectedSaleFixture sells an event's only ticket on the organizer's account.
type connectedSaleFixture struct {
	settlementFixture
	accountID string
}

func newConnectedSaleFixture(t *testing.T, status paymentAccountStatus) connectedSaleFixture {
	t.Helper()
	s := connectedSaleFixture{settlementFixture: newSettlementFixture(t)}
	s.app.config.StripeConnectWebhookSecret = "whsec_connect"
	s.accountID = s.connect(status)
	return s
}

// connect gives the workspace another account in this state and returns its ID. The
// app itself replaces a ready account only after it was disconnected.
func (s connectedSaleFixture) connect(status paymentAccountStatus) string {
	s.t.Helper()
	id := "acct_" + uuid.NewString()
	if s.provider.accounts == nil {
		s.provider.accounts = map[string]paymentAccountStatus{}
	}
	s.provider.accounts[id] = status
	if _, err := s.app.db.Exec(s.t.Context(), `delete from workspace_payment_accounts where workspace_id = $1`, s.workspaceID); err != nil {
		s.t.Fatal(err)
	}
	if _, err := s.app.db.Exec(s.t.Context(), `
		insert into workspace_payment_accounts (workspace_id, provider_idempotency_key, display_name, country, provider_account_id, created_by_person_id)
		select id, $2, name, 'US', $2, (select person_id from workspace_members where workspace_id = $1 limit 1)
		from workspaces where id = $1
	`, s.workspaceID, id); err != nil {
		s.t.Fatal(err)
	}
	if err := s.app.checkPaymentAccount(s.t.Context(), id); err != nil {
		s.t.Fatal(err)
	}
	return id
}

// account returns what the workspace page shows after asking the provider.
func (s connectedSaleFixture) account() map[string]any {
	s.t.Helper()
	return mustObject(s.t, postJSON(s.t, s.app, s.ownerCookie, "/api/workspaces/"+s.workspaceID+"/payment-account/check", map[string]any{}, http.StatusOK).JSON)
}

func (s connectedSaleFixture) sold() checkoutSessionRequest {
	s.t.Helper()
	if len(s.provider.sessions) != 1 {
		s.t.Fatalf("checkouts = %v", s.provider.sessions)
	}
	var request checkoutSessionRequest
	for _, request = range s.provider.sessions {
	}
	return request
}

// notice delivers a signed notice from accountID to the organizers' endpoint.
func (s connectedSaleFixture) notice(accountID string, kind stripe.EventType, object map[string]any) {
	s.t.Helper()
	fx := paymentAccountFixture{lifecycleFixture: s.lifecycleFixture}
	if code := fx.notice(s.t, "whsec_connect", map[string]any{
		"id": testStripeEventID(s.t, "evt_"+uuid.NewString()), "account": accountID, "type": string(kind), "data": map[string]any{"object": object},
	}); code != http.StatusOK {
		s.t.Fatalf("%s from %s = %d", kind, accountID, code)
	}
}

func (s connectedSaleFixture) paidSession(request checkoutSessionRequest) map[string]any {
	return map[string]any{
		"id": s.provider.id(request), "object": "checkout.session", "payment_status": "paid", "amount_total": request.AmountCents, "currency": request.Currency,
		"metadata": map[string]string{"ticket_id": request.TicketID, "event_id": request.EventID, "checkout_attempt_id": request.CheckoutAttemptID},
	}
}

func (s connectedSaleFixture) remaining() float64 {
	s.t.Helper()
	return mustObject(s.t, getJSON(s.t, s.app, nil, "/api/public/events/"+s.slug, http.StatusOK).JSON)["remainingTickets"].(float64)
}

func (s connectedSaleFixture) noticesKept() int {
	s.t.Helper()
	var kept int
	if err := s.app.db.QueryRow(s.t.Context(), `select count(*) from payment_webhook_events where ticket_id in (select id from tickets where event_id = $1) or event_id = $1`, s.eventID).Scan(&kept); err != nil {
		s.t.Fatal(err)
	}
	return kept
}

func TestTicketIsPaidAndRefundedOnTheOrganizersAccount(t *testing.T) {
	s := newConnectedSaleFixture(t, accountReady)
	s.buy(http.StatusOK)
	request := s.sold()
	if request.AccountID != s.accountID {
		t.Fatalf("charged on %q, want %q", request.AccountID, s.accountID)
	}
	payment := map[string]any{"object": "charge", "amount": 1500, "currency": "usd", "refunded": true, "amount_refunded": 1500, "payment_intent": "pi_" + request.CheckoutAttemptID}

	// The workspace moves to another account while the guest is paying.
	other := s.connect(accountReady)

	// An organizer can put any metadata on a checkout in their own account.
	copied := s.paidSession(request)
	s.notice(other, stripe.EventTypeCheckoutSessionCompleted, copied)
	copied["id"] = "cs_forged"
	s.notice(other, stripe.EventTypeCheckoutSessionCompleted, copied)
	s.notice(s.accountID, stripe.EventTypeCheckoutSessionCompleted, copied)
	copied["metadata"] = map[string]string{"ticket_id": request.TicketID, "event_id": request.EventID}
	s.notice(other, stripe.EventTypeCheckoutSessionCompleted, copied)
	s.notice(other, stripe.EventTypeCheckoutSessionExpired, s.paidSession(request))
	s.expect("pending", "ready")
	if s.noticesKept() != 0 || len(s.problems()) != 0 {
		t.Fatalf("notices from another account left %d records and problems %v", s.noticesKept(), s.problems())
	}

	for range 2 {
		s.notice(s.accountID, stripe.EventTypeCheckoutSessionCompleted, s.paidSession(request))
	}
	s.expect("paid", "fulfilled")

	s.notice(other, stripe.EventTypeChargeRefunded, payment)
	s.expect("paid", "fulfilled")
	s.provider.add(s.provider.id(request), paymentRefund{ID: "re_dashboard", Status: refundSucceeded, AmountCents: 1500})
	s.notice(s.accountID, stripe.EventTypeChargeRefunded, payment)
	s.expect("refunded", "fulfilled")
	if s.remaining() != 1 || len(s.problems()) != 0 {
		t.Fatalf("after the refund: remaining=%v problems=%v", s.remaining(), s.problems())
	}
}

// The money goes back from the account that took it, whichever one sells now.
func TestEventPageRefundUsesTheAccountThatTookThePayment(t *testing.T) {
	s := newConnectedSaleFixture(t, accountReady)
	s.buy(http.StatusOK)
	request := s.sold()
	s.notice(s.accountID, stripe.EventTypeCheckoutSessionCompleted, s.paidSession(request))
	s.connect(accountReady)
	postJSON(t, s.app, s.ownerCookie, "/api/events/"+s.eventID+"/paid-tickets/"+request.TicketID+"/refund", map[string]any{}, http.StatusOK)
	s.expect("refunded", "fulfilled")
	if len(s.provider.requests) != 1 {
		t.Fatalf("refund requests = %v", s.provider.requests)
	}
	for _, refund := range s.provider.requests {
		if refund.AccountID != s.accountID || refund.SessionID != s.provider.id(request) || refund.AmountCents != 1500 {
			t.Fatalf("refund request = %+v, want account %q", refund, s.accountID)
		}
	}
}

func TestDisputeOnTheOrganizersAccountIsShown(t *testing.T) {
	s := newConnectedSaleFixture(t, accountReady)
	s.buy(http.StatusOK)
	request := s.sold()
	s.notice(s.accountID, stripe.EventTypeCheckoutSessionCompleted, s.paidSession(request))
	s.notice(s.accountID, stripe.EventTypeChargeDisputeCreated, map[string]any{"object": "dispute", "amount": 1500, "currency": "usd", "status": "needs_response", "payment_intent": "pi_" + request.CheckoutAttemptID})
	s.expect("paid", "fulfilled")
	if problems := s.problems(); len(problems) != 1 || mustObject(t, problems[0])["reason"] != "disputed" {
		t.Fatalf("problems = %v", problems)
	}
}

// A notice about the platform's account cannot settle a checkout that was made on
// an organizer's, and the platform's endpoint leaves organizers' notices alone.
func TestPlatformNoticeDoesNotSettleAnOrganizersCheckout(t *testing.T) {
	s := newConnectedSaleFixture(t, accountReady)
	s.buy(http.StatusOK)
	request := s.sold()
	event := checkoutAttemptEvent(t, testStripeEventID(t, "evt_platform"), s.provider.id(request), request.TicketID, request.EventID, request.CheckoutAttemptID)
	if err := s.app.processStripeWebhookEvent(t.Context(), event); err != nil {
		t.Fatal(err)
	}
	s.expect("pending", "ready")
	if problems := s.problems(); len(problems) != 1 || mustObject(t, problems[0])["reason"] != "attempt_mismatch" {
		t.Fatalf("problems = %v", problems)
	}
}

func TestCheckoutIsSettledOnTheAccountThatStartedIt(t *testing.T) {
	for name, tc := range map[string]struct {
		paid            bool
		ticket, attempt string
	}{
		"unpaid": {false, "cancelled", "expired"},
		"paid":   {true, "paid", "fulfilled"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newConnectedSaleFixture(t, accountReady)
			s.provider.dropReply = true
			s.buy(http.StatusBadGateway)
			s.provider.dropReply = false
			s.connect(accountReady)
			s.later(false) // The repeated request must match the first one.
			s.expect("pending", "ready")
			s.provider.paid = tc.paid
			s.later(true)
			s.expect(tc.ticket, tc.attempt)
			if len(s.provider.sessions) != 1 || len(s.problems()) != 0 {
				t.Fatalf("checkouts=%v problems=%v", s.provider.sessions, s.problems())
			}
		})
	}
}

func TestPaidSalesStopWithTheOrganizersAccount(t *testing.T) {
	s := newConnectedSaleFixture(t, accountReady)
	owner := s.ownerCookie
	draft := mustString(t, createEventWithPricing(t, s.lifecycleFixture, "Draft", 5, "fixed", 1500, "usd"), "id")
	free := mustString(t, createEvent(t, s.lifecycleFixture, "Free", 5), "id")
	open := mustString(t, createEventWithPricing(t, s.lifecycleFixture, "Open", 5, "fixed", 1500, "usd"), "id")
	openSlug := mustString(t, publishEvent(t, s.lifecycleFixture, open), "publicSlug")
	s.buy(http.StatusOK)
	s.notice(s.accountID, stripe.EventTypeCheckoutSessionCompleted, s.paidSession(s.sold()))

	stopped := func(why string) {
		t.Helper()
		for _, reply := range []testResponse{
			patchJSON(t, s.app, owner, "/api/events/"+free, map[string]any{"pricingMode": "fixed", "ticketPriceCents": 1500}, http.StatusConflict),
			postJSON(t, s.app, owner, "/api/events/"+draft+"/publish", map[string]any{}, http.StatusConflict),
		} {
			if !strings.Contains(reply.Body, "Stripe account cannot take payments") {
				t.Fatalf("%s: %s", why, reply.Body)
			}
		}
		if reply := postJSON(t, s.app, nil, "/api/public/events/"+openSlug+"/paid-reservations", map[string]any{"email": s.email("late")}, http.StatusConflict); !strings.Contains(reply.Body, ticketsNotOnSale) {
			t.Fatalf("%s: %s", why, reply.Body)
		}
		s.expect("paid", "fulfilled")
		if len(s.provider.sessions) != 1 {
			t.Fatalf("%s: a checkout was started: %v", why, s.provider.sessions)
		}
	}
	if got := s.account(); got["status"] != "ready" || got["salesStopped"] != false {
		t.Fatalf("ready account = %v", got)
	}
	// This workspace may also sell on the platform's account. It must not go back.
	s.provider.accounts[s.accountID] = accountBlocked
	if got := s.account(); got["status"] != "blocked" || got["salesStopped"] != true {
		t.Fatalf("blocked account = %v", got)
	}
	stopped("blocked")
	delete(s.provider.accounts, s.accountID)
	if got := s.account(); got["status"] != "disconnected" || got["salesStopped"] != true {
		t.Fatalf("disconnected account = %v", got)
	}
	stopped("disconnected")
	next := s.connect(accountNeedsDetails)
	stopped("replaced, not ready yet")

	s.provider.accounts[next] = accountReady
	s.account()
	publishEvent(t, s.lifecycleFixture, draft)
	postJSON(t, s.app, nil, "/api/public/events/"+openSlug+"/paid-reservations", map[string]any{"email": s.email("late")}, http.StatusOK)
	var onNext int
	for _, request := range s.provider.sessions {
		if request.AccountID == next {
			onNext++
		}
	}
	if onNext != 1 {
		t.Fatalf("checkouts = %v", s.provider.sessions)
	}
}

func TestWorkspaceWithoutAReadyAccount(t *testing.T) {
	s := newConnectedSaleFixture(t, accountNeedsDetails)

	// A workspace the operator sells for goes on selling until its own account is
	// ready.
	s.buy(http.StatusOK)
	if got := s.sold().AccountID; got != "" {
		t.Fatalf("charged on %q", got)
	}

	s.app.config.PaidTicketWorkspaceIDs = []string{uuid.NewString()}
	free := mustString(t, createEvent(t, s.lifecycleFixture, "Free", 5), "id")
	reply := patchJSON(t, s.app, s.ownerCookie, "/api/events/"+free, map[string]any{"pricingMode": "fixed", "ticketPriceCents": 1500}, http.StatusConflict)
	if !strings.Contains(reply.Body, "connect a Stripe account") {
		t.Fatalf("reply = %s", reply.Body)
	}
}

// An account that was ready counts even if it never sold anything.
func TestReplacingAnUnusedAccountDoesNotMoveSalesToThePlatform(t *testing.T) {
	s := newConnectedSaleFixture(t, accountReady)
	delete(s.provider.accounts, s.accountID)
	s.account()
	s.connect(accountNeedsDetails)
	s.buy(http.StatusConflict)
	if got := s.account(); got["status"] != "needs_details" || got["salesStopped"] != true || len(s.provider.sessions) != 0 {
		t.Fatalf("account = %v, checkouts = %v", got, s.provider.sessions)
	}
}

// Organizers can edit the metadata of checkouts in their own account. Settling one
// must not carry that onto another workspace's event, or lose the guest's ticket.
func TestSettlementDoesNotTrustTheOrganizersMetadata(t *testing.T) {
	s := newConnectedSaleFixture(t, accountReady)
	victim := mustString(t, createEvent(t, s.lifecycleFixture, "Victim", 5), "id")
	s.buy(http.StatusOK)
	s.provider.metadata = map[string]string{"event_id": victim}
	s.provider.paid = true
	s.later(true)
	s.expect("paid", "fulfilled")
	if problems := getJSON(t, s.app, s.ownerCookie, "/api/events/"+victim+"/payment-problems", http.StatusOK).JSON.([]any); len(problems) != 0 || len(s.problems()) != 0 {
		t.Fatalf("problems on the other event = %v, on this one = %v", problems, s.problems())
	}
}

func TestDisconnectedAccountFreesTheTicketsItWasSelling(t *testing.T) {
	t.Run("before the guest gets a checkout", func(t *testing.T) {
		s := newConnectedSaleFixture(t, accountReady)
		delete(s.provider.accounts, s.accountID)
		s.buy(http.StatusBadGateway)
		var status string
		if err := s.app.db.QueryRow(t.Context(), `select status from workspace_payment_accounts where workspace_id = $1`, s.workspaceID).Scan(&status); err != nil || status != "disconnected" {
			t.Fatalf("account = %s, %v", status, err)
		}
		s.later(false)
		s.expect("pending", "unknown")
		s.later(true)
		s.expect("cancelled", "expired")
		if len(s.problems()) != 0 || s.remaining() != 1 {
			t.Fatalf("remaining=%v problems=%v", s.remaining(), s.problems())
		}
	})

	t.Run("while the guest may be paying", func(t *testing.T) {
		s := newConnectedSaleFixture(t, accountReady)
		s.buy(http.StatusOK)
		delete(s.provider.accounts, s.accountID)
		s.later(false)
		s.expect("pending", "ready")
		for range 2 {
			s.later(true)
		}
		s.expect("cancelled", "expired")
		problems := s.problems()
		if len(problems) != 1 || s.remaining() != 1 {
			t.Fatalf("remaining=%v problems=%v", s.remaining(), problems)
		}
		if problem := mustObject(t, problems[0]); problem["reason"] != "account_disconnected" || problem["amountReceivedCents"] != nil {
			t.Fatalf("problem = %v", problem)
		}
	})
}
