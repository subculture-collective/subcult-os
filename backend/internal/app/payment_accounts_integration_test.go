package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	stripewebhook "github.com/stripe/stripe-go/v85/webhook"
)

// accountProvider keeps organizers' accounts the way Stripe does: one for each
// idempotency key, and an error when a key is reused for another request.
type accountProvider struct {
	paymentProvider
	mu       sync.Mutex
	requests map[string]paymentAccountRequest
	ids      map[string]string
	statuses map[string]paymentAccountStatus
	asked    int
	returns  []string
	// dropReply loses the answer to a request that worked.
	refuse, outage, dropReply bool
}

func newAccountProvider() *accountProvider {
	return &accountProvider{requests: map[string]paymentAccountRequest{}, ids: map[string]string{}, statuses: map[string]paymentAccountStatus{}}
}

func (p *accountProvider) CreateAccount(_ context.Context, req paymentAccountRequest) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.outage {
		return "", errors.New("SENTINEL provider detail")
	}
	if p.refuse {
		return "", errAccountRefused
	}
	if first, ok := p.requests[req.IdempotencyKey]; ok && first != req {
		return "", errors.New("idempotency key was used for another request")
	}
	if p.ids[req.IdempotencyKey] == "" {
		id := fmt.Sprintf("acct_%s_%d", req.IdempotencyKey, len(p.ids)+1)
		p.requests[req.IdempotencyKey], p.ids[req.IdempotencyKey], p.statuses[id] = req, id, accountNeedsDetails
	}
	if p.dropReply {
		return "", errors.New("connection lost")
	}
	return p.ids[req.IdempotencyKey], nil
}

func (p *accountProvider) AccountSetupURL(_ context.Context, accountID, returnURL, expiredURL string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.statuses[accountID] == "" {
		return "", errAccountGone
	}
	p.returns = []string{returnURL, expiredURL}
	return "https://connect.example/" + accountID, nil
}

func (p *accountProvider) AccountStatus(_ context.Context, accountID string) (paymentAccountStatus, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.asked++
	if p.outage {
		return "", errors.New("SENTINEL provider detail")
	}
	if p.statuses[accountID] == "" {
		return "", errAccountGone
	}
	return p.statuses[accountID], nil
}

type paymentAccountFixture struct {
	lifecycleFixture
	provider *accountProvider
	path     string
}

func newPaymentAccountFixture(t *testing.T) paymentAccountFixture {
	t.Helper()
	fx := paymentAccountFixture{lifecycleFixture: newLifecycleFixture(t), provider: newAccountProvider()}
	fx.app.payments = fx.provider
	fx.app.config.StripeWebhookSecret, fx.app.config.StripeConnectWebhookSecret = "whsec_platform", "whsec_connect"
	fx.path = "/api/workspaces/" + fx.workspaceID + "/payment-account"
	return fx
}

func (fx paymentAccountFixture) account(t *testing.T) map[string]any {
	t.Helper()
	return mustObject(t, getJSON(t, fx.app, fx.ownerCookie, fx.path, http.StatusOK).JSON)
}

func (fx paymentAccountFixture) setUp(t *testing.T, country string, want int) testResponse {
	t.Helper()
	return postJSON(t, fx.app, fx.ownerCookie, fx.path+"/setup", map[string]any{"country": country}, want)
}

// notice sends a signed notice about an account, as Stripe does.
func (fx paymentAccountFixture) notice(t *testing.T, secret string, change map[string]any) int {
	t.Helper()
	event := map[string]any{"id": testStripeEventID(t, "evt_account"), "object": "event", "type": "account.updated", "livemode": false, "data": map[string]any{"object": map[string]any{"object": "account", "charges_enabled": true}}}
	for key, value := range change {
		event[key] = value
	}
	raw, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	request := httptest.NewRequest(http.MethodPost, "/api/stripe/connect/webhook", bytes.NewReader(raw))
	request.Header.Set("Stripe-Signature", fmt.Sprintf("t=%d,v1=%x", now.Unix(), stripewebhook.ComputeSignature(now, raw, secret)))
	response := httptest.NewRecorder()
	fx.app.Handler().ServeHTTP(response, request)
	return response.Code
}

func TestOwnerConnectsAPaymentAccount(t *testing.T) {
	fx := newPaymentAccountFixture(t)
	if got := fx.account(t); got["available"] != true || got["status"] != "none" || got["accountId"] != nil {
		t.Fatalf("before setup = %v", got)
	}
	fx.setUp(t, "", http.StatusBadRequest)
	fx.setUp(t, "United States", http.StatusBadRequest)

	first := mustString(t, fx.setUp(t, "us", http.StatusOK).JSON, "url")
	again := mustString(t, fx.setUp(t, "", http.StatusOK).JSON, "url")
	if first != again || len(fx.provider.ids) != 1 {
		t.Fatalf("setup opened %d accounts: %s, %s", len(fx.provider.ids), first, again)
	}
	back := "http://public.test/workspace?stripe=back&workspaceId=" + fx.workspaceID
	if fx.provider.returns[0] != back || fx.provider.returns[1] != strings.Replace(back, "=back", "=expired", 1) {
		t.Fatalf("return addresses = %v", fx.provider.returns)
	}
	account := fx.account(t)
	id := mustString(t, account, "accountId")
	if account["status"] != "needs_details" || account["country"] != "US" || account["countryFixed"] != false || account["checkedAt"] != nil {
		t.Fatalf("after setup = %v", account)
	}

	// Coming back from Stripe proves nothing, so the state is read from Stripe.
	for _, status := range []paymentAccountStatus{accountChecking, accountReady, accountBlocked} {
		fx.provider.statuses[id] = status
		checked := mustObject(t, postJSON(t, fx.app, fx.ownerCookie, fx.path+"/check", map[string]any{}, http.StatusOK).JSON)
		if checked["status"] != string(status) || checked["checkedAt"] == nil || checked["countryFixed"] != (status != accountChecking) {
			t.Fatalf("checked %s = %v", status, checked)
		}
	}
	fx.provider.outage = true
	failed := postJSON(t, fx.app, fx.ownerCookie, fx.path+"/check", map[string]any{}, http.StatusBadGateway)
	if strings.Contains(failed.Body, "SENTINEL") || fx.account(t)["status"] != "blocked" {
		t.Fatalf("an outage changed the account or leaked: %s", failed.Body)
	}

	var trail string
	if err := fx.app.db.QueryRow(t.Context(), `
		select string_agg(action || ' ' || coalesce(metadata->>'to', ''), ', ' order by created_at, id)
		from audit_entries where subject_id = $1 and action like 'workspace.payment_account%'
	`, fx.workspaceID).Scan(&trail); err != nil {
		t.Fatal(err)
	}
	if want := "workspace.payment_account_opened , workspace.payment_account_status_changed checking, workspace.payment_account_status_changed ready, workspace.payment_account_status_changed blocked"; trail != want {
		t.Fatalf("audit = %s", trail)
	}
}

func TestPaymentAccountPermissions(t *testing.T) {
	fx := newPaymentAccountFixture(t)
	fx.setUp(t, "US", http.StatusOK)
	_, memberID := memberIdentity(t, fx.lifecycleFixture)
	for role, see := range map[string]int{
		roleFinance: http.StatusOK, roleOrganizer: http.StatusForbidden, roleDoor: http.StatusForbidden,
		roleCrew: http.StatusForbidden, roleMember: http.StatusForbidden, roleParticipant: http.StatusForbidden,
	} {
		if _, err := fx.app.db.Exec(t.Context(), `update workspace_members set role = $2 where id = $1`, memberID, role); err != nil {
			t.Fatal(err)
		}
		getJSON(t, fx.app, fx.memberCookie, fx.path, see)
		postJSON(t, fx.app, fx.memberCookie, fx.path+"/check", map[string]any{}, see)
		postJSON(t, fx.app, fx.memberCookie, fx.path+"/setup", map[string]any{"country": "US"}, http.StatusForbidden)
	}
	getJSON(t, fx.app, nil, fx.path, http.StatusUnauthorized)
	postJSON(t, fx.app, nil, fx.path+"/setup", map[string]any{"country": "US"}, http.StatusUnauthorized)

	// Another workspace's owner is a stranger here.
	other := newLifecycleFixture(t, fx.app)
	getJSON(t, fx.app, other.ownerCookie, fx.path, http.StatusForbidden)
	postJSON(t, fx.app, other.ownerCookie, fx.path+"/setup", map[string]any{"country": "US"}, http.StatusForbidden)
	if len(fx.provider.ids) != 1 {
		t.Fatalf("a refused request opened an account: %v", fx.provider.ids)
	}
}

func TestPaymentAccountsAreOffWithoutTheirSigningSecret(t *testing.T) {
	fx := newPaymentAccountFixture(t)
	fx.app.config.StripeConnectWebhookSecret = ""
	if got := fx.account(t); got["available"] != false || got["status"] != "none" {
		t.Fatalf("account = %v", got)
	}
	fx.setUp(t, "US", http.StatusServiceUnavailable)
	if code := fx.notice(t, "", map[string]any{"account": "acct_x"}); code != http.StatusServiceUnavailable {
		t.Fatalf("notice without a secret = %d", code)
	}
	if len(fx.provider.ids) != 0 {
		t.Fatal("an account was opened while the feature is off")
	}
}

func TestPaymentAccountSetupOpensOneAccount(t *testing.T) {
	t.Run("two tabs", func(t *testing.T) {
		fx := newPaymentAccountFixture(t)
		var wg sync.WaitGroup
		for range 6 {
			wg.Go(func() {
				request := httptest.NewRequest(http.MethodPost, fx.path+"/setup", strings.NewReader(`{"country":"US"}`))
				request.Header.Set("Content-Type", "application/json")
				request.AddCookie(fx.ownerCookie)
				response := httptest.NewRecorder()
				fx.app.Handler().ServeHTTP(response, request)
				if response.Code != http.StatusOK {
					t.Errorf("setup = %d %s", response.Code, response.Body)
				}
			})
		}
		wg.Wait()
		if len(fx.provider.ids) != 1 {
			t.Fatalf("accounts = %v", fx.provider.ids)
		}
	})

	t.Run("lost answer", func(t *testing.T) {
		fx := newPaymentAccountFixture(t)
		fx.provider.dropReply = true
		fx.setUp(t, "US", http.StatusBadGateway)
		if got := fx.account(t); got["status"] != "none" || got["country"] != "US" {
			t.Fatalf("after a lost answer = %v", got)
		}
		// The repeat must match the first request, even if the name changed.
		if _, err := fx.app.db.Exec(t.Context(), `update workspaces set name = 'Renamed' where id = $1`, fx.workspaceID); err != nil {
			t.Fatal(err)
		}
		fx.provider.dropReply = false
		fx.setUp(t, "US", http.StatusOK)
		if len(fx.provider.ids) != 1 {
			t.Fatalf("accounts = %v", fx.provider.ids)
		}
	})
}

func TestPaymentAccountCanBeReplacedOnlyWhenUnusable(t *testing.T) {
	fx := newPaymentAccountFixture(t)
	fx.provider.refuse = true
	fx.setUp(t, "KP", http.StatusConflict)
	if got := fx.account(t); got["status"] != "none" || got["country"] != nil {
		t.Fatalf("a refused request was kept: %v", got)
	}
	fx.provider.refuse = false

	fx.setUp(t, "GB", http.StatusOK)
	wrong := mustString(t, fx.account(t), "accountId")
	fx.setUp(t, "US", http.StatusOK)
	account := fx.account(t)
	id := mustString(t, account, "accountId")
	if id == wrong || account["country"] != "US" {
		t.Fatalf("the wrong country was kept: %v", account)
	}

	// Once it has been ready it holds the organizer's money, so it stays.
	fx.provider.statuses[id] = accountReady
	postJSON(t, fx.app, fx.ownerCookie, fx.path+"/check", map[string]any{}, http.StatusOK)
	fx.setUp(t, "GB", http.StatusOK)
	if got := fx.account(t); got["accountId"] != id || got["country"] != "US" {
		t.Fatalf("a used account was replaced: %v", got)
	}

	// Until the organizer disconnects it.
	delete(fx.provider.statuses, id)
	fx.setUp(t, "", http.StatusConflict)
	if got := fx.account(t); got["status"] != "disconnected" || got["countryFixed"] != false {
		t.Fatalf("after disconnecting = %v", got)
	}
	fx.setUp(t, "", http.StatusBadRequest)
	fx.setUp(t, "GB", http.StatusOK)
	if got := fx.account(t); got["accountId"] == id || got["status"] != "needs_details" || got["country"] != "GB" {
		t.Fatalf("after connecting again = %v", got)
	}
}

func TestConnectedAccountNotices(t *testing.T) {
	fx := newPaymentAccountFixture(t)
	fx.setUp(t, "US", http.StatusOK)
	id := mustString(t, fx.account(t), "accountId")
	asked := func(want int, why string) {
		t.Helper()
		if fx.provider.asked != want {
			t.Fatalf("%s: asked Stripe %d times, want %d", why, fx.provider.asked, want)
		}
	}
	for name, tc := range map[string]struct {
		secret string
		change map[string]any
		want   int
	}{
		"platform secret":  {"whsec_platform", map[string]any{"account": id}, http.StatusBadRequest},
		"no account":       {"whsec_connect", nil, http.StatusBadRequest},
		"unknown account":  {"whsec_connect", map[string]any{"account": "acct_stranger"}, http.StatusOK},
		"other mode":       {"whsec_connect", map[string]any{"account": id, "livemode": true}, http.StatusOK},
		"unrelated notice": {"whsec_connect", map[string]any{"account": id, "type": "payout.paid"}, http.StatusOK},
	} {
		if code := fx.notice(t, tc.secret, tc.change); code != tc.want {
			t.Errorf("%s = %d, want %d", name, code, tc.want)
		}
	}
	asked(0, "notices that change nothing")

	// The notice says the account can take payments. Stripe says otherwise.
	if code := fx.notice(t, "whsec_connect", map[string]any{"account": id}); code != http.StatusOK {
		t.Fatalf("notice = %d", code)
	}
	asked(1, "account.updated")
	if got := fx.account(t); got["status"] != "needs_details" || got["checkedAt"] == nil {
		t.Fatalf("a notice was trusted: %v", got)
	}
	fx.provider.statuses[id] = accountReady
	fx.notice(t, "whsec_connect", map[string]any{"account": id})
	if got := fx.account(t); got["status"] != "ready" {
		t.Fatalf("after becoming ready = %v", got)
	}

	fx.provider.outage = true
	if code := fx.notice(t, "whsec_connect", map[string]any{"account": id}); code != http.StatusInternalServerError {
		t.Fatalf("notice during an outage = %d; Stripe would not send it again", code)
	}
	fx.provider.outage = false
	delete(fx.provider.statuses, id)
	fx.notice(t, "whsec_connect", map[string]any{"account": id, "type": "account.application.deauthorized"})
	if got := fx.account(t); got["status"] != "disconnected" {
		t.Fatalf("after deauthorizing = %v", got)
	}
}
