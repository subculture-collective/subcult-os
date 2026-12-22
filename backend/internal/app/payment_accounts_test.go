package app

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stripe/stripe-go/v85"
)

func TestStripeAccountRequests(t *testing.T) {
	var sent struct {
		DisplayName string `json:"display_name"`
		Dashboard   string
		Identity    struct{ Country string }
		Defaults    struct{ Responsibilities map[string]string }
	}
	var body string
	status, reply := http.StatusOK, `{"id":"acct_1","url":"https://connect.stripe.test/setup"}`
	provider := stripeProviderFor(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
		if r.Header.Get("Stripe-Account") != "" || r.Header.Get("Stripe-Context") != "" {
			t.Errorf("%s was sent on behalf of an account", r.URL.Path)
		}
		if r.URL.Path == "/v2/core/accounts" && r.Header.Get("Idempotency-Key") != "key" {
			t.Errorf("idempotency key = %q", r.Header.Get("Idempotency-Key"))
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	})

	id, err := provider.CreateAccount(t.Context(), paymentAccountRequest{IdempotencyKey: "key", DisplayName: "Signal Collective", Country: "US"})
	if err != nil || id != "acct_1" {
		t.Fatalf("account = %q, %v", id, err)
	}
	if err := json.Unmarshal([]byte(body), &sent); err != nil {
		t.Fatal(err)
	}
	if sent.DisplayName != "Signal Collective" || sent.Dashboard != "full" || sent.Identity.Country != "US" || sent.Defaults.Responsibilities["fees_collector"] != "stripe" || sent.Defaults.Responsibilities["losses_collector"] != "stripe" || !strings.Contains(body, `"merchant":{"capabilities":{"card_payments":{"requested":true}}}`) {
		t.Fatalf("request = %s", body)
	}
	link, err := provider.AccountSetupURL(t.Context(), "acct_1", "https://x.test/back", "https://x.test/expired")
	if err != nil || link != "https://connect.stripe.test/setup" {
		t.Fatalf("link = %q, %v", link, err)
	}
	if !strings.Contains(body, `"return_url":"https://x.test/back"`) || !strings.Contains(body, `"refresh_url":"https://x.test/expired"`) {
		t.Fatalf("link request = %s", body)
	}

	for code, want := range map[int]struct{ create, use error }{
		http.StatusBadRequest: {create: errAccountRefused},
		http.StatusForbidden:  {use: errAccountGone},
		http.StatusConflict:   {},
	} {
		status, reply = code, `{"error":{"code":"some_code","message":"no"}}`
		_, createErr := provider.CreateAccount(t.Context(), paymentAccountRequest{IdempotencyKey: "key", DisplayName: "x", Country: "US"})
		_, linkErr := provider.AccountSetupURL(t.Context(), "acct_1", "https://x.test", "https://x.test")
		_, statusErr := provider.AccountStatus(t.Context(), "acct_1")
		for call, got := range map[string]struct{ err, want, other error }{
			"create": {createErr, want.create, errAccountRefused},
			"link":   {linkErr, want.use, errAccountGone},
			"status": {statusErr, want.use, errAccountGone},
		} {
			if got.err == nil || errors.Is(got.err, got.other) != (got.want != nil) {
				t.Errorf("%d %s: %v", code, call, got.err)
			}
		}
	}
}

func TestStatusOfStripeAccount(t *testing.T) {
	const cards = `{"configuration":{"merchant":{"capabilities":{"card_payments":%}}}}`
	for reply, want := range map[string]paymentAccountStatus{
		`{"status":"active"}`: accountReady,
		`{"status":"restricted","status_details":[{"code":"requirements_past_due","resolution":"provide_info"}]}`:              accountNeedsDetails,
		`{"status":"restricted","status_details":[{"code":"requirements_pending_verification","resolution":"no_resolution"}]}`: accountChecking,
		`{"status":"pending","status_details":[{"code":"determining_status","resolution":"no_resolution"}]}`:                   accountChecking,
		`{"status":"pending"}`: accountChecking,
		`{"status":"pending","status_details":[{"code":"determining_status","resolution":"no_resolution"},{"code":"requirements_past_due","resolution":"provide_info"}]}`: accountNeedsDetails,
		`{"status":"restricted","status_details":[{"code":"restricted_other","resolution":"contact_stripe"}]}`:                                                            accountBlocked,
		`{"status":"unsupported","status_details":[{"code":"unsupported_country","resolution":"no_resolution"}]}`:                                                         accountBlocked,
		`{"status":"rejected"}`: accountBlocked,
	} {
		var account stripe.V2CoreAccount
		if err := json.Unmarshal([]byte(strings.Replace(cards, "%", reply, 1)), &account); err != nil {
			t.Fatal(err)
		}
		if got := statusOfStripeAccount(&account); got != want {
			t.Errorf("%s: %s, want %s", reply, got, want)
		}
		account.Closed = true
		if got := statusOfStripeAccount(&account); got != accountDisconnected {
			t.Errorf("closed %s: %s", reply, got)
		}
	}
	if got := statusOfStripeAccount(&stripe.V2CoreAccount{}); got != accountBlocked {
		t.Errorf("no capability: %s", got)
	}
}

func TestStripeLiveMode(t *testing.T) {
	for key, want := range map[string]bool{"": false, "sk_test_1": false, "rk_test_1": false, "sk_live_1": true, " rk_live_1 ": true} {
		if got := (Config{StripeSecretKey: key}).stripeLiveMode(); got != want {
			t.Errorf("%q: %v", key, got)
		}
	}
}
