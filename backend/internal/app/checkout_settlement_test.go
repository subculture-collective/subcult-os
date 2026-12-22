package app

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stripe/stripe-go/v85"
)

func stripeProviderFor(t *testing.T, handler http.HandlerFunc) *stripePaymentProvider {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	backends := stripe.NewBackendsWithConfig(&stripe.BackendConfig{URL: stripe.String(server.URL), MaxNetworkRetries: stripe.Int64(0), LeveledLogger: &stripe.LeveledLogger{Level: stripe.LevelNull}})
	return &stripePaymentProvider{client: stripe.NewClient("sk_test_fake", stripe.WithBackends(backends))}
}

func TestStripeCheckoutHoldRequests(t *testing.T) {
	ends := time.Now().Add(checkoutHoldLifetime).Truncate(time.Second)
	request := checkoutSessionRequest{TicketID: "t", EventID: "e", CheckoutAttemptID: "a", ProviderIdempotencyKey: "key", EventTitle: "Show", AmountCents: 1500, Currency: "usd", SuccessURL: "https://x.test/s", CancelURL: "https://x.test/c", ExpiresAt: ends}
	for param, never := range map[string]bool{"expires_at": true, "success_url": false} {
		provider := stripeProviderFor(t, func(w http.ResponseWriter, r *http.Request) {
			_ = r.ParseForm()
			if r.Form.Get("expires_at") != fmt.Sprint(ends.Unix()) || r.Header.Get("Idempotency-Key") != "key" {
				t.Errorf("sent expires_at=%q key=%q", r.Form.Get("expires_at"), r.Header.Get("Idempotency-Key"))
			}
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprintf(w, `{"error":{"type":"invalid_request_error","param":%q}}`, param)
		})
		if _, err := provider.CreateCheckoutSession(t.Context(), request); err == nil || errors.Is(err, errCheckoutNeverCreated) != never {
			t.Errorf("%s: err=%v", param, err)
		}
	}
}

func TestStripeEndCheckoutSession(t *testing.T) {
	for status, want := range map[string]struct{ paid, fails bool }{"complete": {paid: true}, "expired": {}, "open": {fails: true}} {
		provider := stripeProviderFor(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = fmt.Fprint(w, `{"error":{"type":"invalid_request_error"}}`)
				return
			}
			_, _ = fmt.Fprintf(w, `{"id":"cs_1","object":"checkout.session","status":%q,"amount_total":1500,"currency":"usd"}`, status)
		})
		outcome, err := provider.EndCheckoutSession(t.Context(), "", "cs_1")
		if (err != nil) != want.fails || outcome.Paid != want.paid || (err == nil && outcome.Session.ID != "cs_1") {
			t.Errorf("%s: outcome=%+v err=%v", status, outcome, err)
		}
	}
}

func TestStripeCheckoutForPayment(t *testing.T) {
	for name, want := range map[string]struct {
		reply, checkout string
		fails           bool
	}{
		"found":   {reply: `{"object":"list","data":[{"id":"cs_1","object":"checkout.session"}],"has_more":false}`, checkout: "cs_1"},
		"none":    {reply: `{"object":"list","data":[],"has_more":false}`},
		"refused": {fails: true},
	} {
		provider := stripeProviderFor(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v1/checkout/sessions" || r.URL.Query().Get("payment_intent") != "pi_1" {
				t.Errorf("%s: asked %s", name, r.URL)
			}
			if want.fails {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = fmt.Fprint(w, `{"error":{"type":"invalid_request_error"}}`)
				return
			}
			_, _ = fmt.Fprint(w, want.reply)
		})
		checkout, err := provider.CheckoutForPayment(t.Context(), "", "pi_1")
		if (err != nil) != want.fails || checkout != want.checkout {
			t.Errorf("%s: checkout=%q err=%v", name, checkout, err)
		}
	}
}

func TestStripeCheckoutsUseTheRightAccount(t *testing.T) {
	calls := map[string]func(*stripePaymentProvider, string) error{
		"create": func(p *stripePaymentProvider, account string) error {
			_, err := p.CreateCheckoutSession(t.Context(), checkoutSessionRequest{AccountID: account, TicketID: "t", EventID: "e", CheckoutAttemptID: "a", ProviderIdempotencyKey: "key", EventTitle: "Show", AmountCents: 1500, Currency: "usd", SuccessURL: "https://x.test/s", CancelURL: "https://x.test/c"})
			return err
		},
		"end": func(p *stripePaymentProvider, account string) error {
			_, err := p.EndCheckoutSession(t.Context(), account, "cs_1")
			return err
		},
		"find": func(p *stripePaymentProvider, account string) error {
			_, err := p.CheckoutForPayment(t.Context(), account, "pi_1")
			return err
		},
	}
	for name, call := range calls {
		for _, account := range []string{"", "acct_1"} {
			var asked int
			status, reply := http.StatusBadRequest, `{"error":{"type":"invalid_request_error"}}`
			provider := stripeProviderFor(t, func(w http.ResponseWriter, r *http.Request) {
				asked++
				if got := r.Header.Get("Stripe-Account"); got != account {
					t.Errorf("%s on %q was sent for account %q", name, account, got)
				}
				w.WriteHeader(status)
				_, _ = fmt.Fprint(w, reply)
			})
			if err := call(provider, account); err == nil || errors.Is(err, errAccountGone) {
				t.Errorf("%s on %q: refused = %v", name, account, err)
			}
			if want := map[string]int{"create": 1, "end": 2, "find": 1}[name]; asked != want {
				t.Errorf("%s asked %d times, want %d", name, asked, want)
			}

			// Stripe says this about an account that is closed or disconnected. A key
			// without the right permission also answers 403, for another reason.
			status = http.StatusForbidden
			for code, gone := range map[string]bool{"account_invalid": account != "" && name != "find", "more_permissions_required": false} {
				reply = fmt.Sprintf(`{"error":{"type":"invalid_request_error","code":%q}}`, code)
				if err := call(provider, account); err == nil || errors.Is(err, errAccountGone) != gone {
					t.Errorf("%s on %q, %s: %v", name, account, code, err)
				}
			}
		}
	}
}
