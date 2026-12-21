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
		outcome, err := provider.EndCheckoutSession(t.Context(), "cs_1")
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
		checkout, err := provider.CheckoutForPayment(t.Context(), "pi_1")
		if (err != nil) != want.fails || checkout != want.checkout {
			t.Errorf("%s: checkout=%q err=%v", name, checkout, err)
		}
	}
}
