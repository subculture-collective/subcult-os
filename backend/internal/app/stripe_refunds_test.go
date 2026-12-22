package app

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"testing"
)

func TestStripeRefundRequests(t *testing.T) {
	for _, account := range []string{"", "acct_1"} {
		var asked []string
		provider := stripeProviderFor(t, func(w http.ResponseWriter, r *http.Request) {
			_ = r.ParseForm()
			asked = append(asked, r.Method+" "+r.URL.Path)
			if got := r.Header.Get("Stripe-Account"); got != account {
				t.Errorf("%s %s was sent for account %q, want %q", r.Method, r.URL.Path, got, account)
			}
			switch {
			case r.Method == http.MethodPost:
				if r.Form.Get("payment_intent") != "pi_1" || r.Form.Get("amount") != "1500" || r.Form.Get("metadata[ticket_refund_id]") != "refund-1" || r.Header.Get("Idempotency-Key") != "ticket-refund-refund-1" {
					t.Errorf("refund form = %v, key %q", r.Form, r.Header.Get("Idempotency-Key"))
				}
				_, _ = fmt.Fprint(w, `{"id":"re_1","object":"refund","status":"succeeded"}`)
			case r.URL.Path == "/v1/refunds":
				if r.Form.Get("payment_intent") != "pi_1" {
					t.Errorf("listed refunds of %v", r.Form)
				}
				_, _ = fmt.Fprint(w, `{"object":"list","has_more":false,"data":[
					{"id":"re_8","amount":100,"status":"canceled"},
					{"id":"re_7","amount":100,"status":"failed","failure_reason":"charge_for_pending_refund_disputed"},
					{"id":"re_6","amount":100,"status":"failed","failure_reason":"insufficient_funds"},
					{"id":"re_5","amount":100,"status":"failed","failure_reason":"expired_or_canceled_card"},
					{"id":"re_4","amount":100,"status":"requires_action"},
					{"id":"re_3","amount":100,"status":"pending","pending_reason":"processing"},
					{"id":"re_2","amount":100,"status":"pending","pending_reason":"insufficient_funds"},
					{"id":"re_1","amount":1500,"status":"succeeded","metadata":{"ticket_refund_id":"refund-1"}}]}`)
			default:
				_, _ = fmt.Fprint(w, `{"id":"cs_1","object":"checkout.session","payment_intent":"pi_1"}`)
			}
		})
		if err := provider.RefundCheckout(t.Context(), refundRequest{RefundID: "refund-1", AccountID: account, SessionID: "cs_1", AmountCents: 1500}); err != nil {
			t.Fatal(err)
		}
		refunds, err := provider.CheckoutRefunds(t.Context(), account, "cs_1")
		if err != nil {
			t.Fatal(err)
		}
		if want := []paymentRefund{
			{ID: "re_8", Status: refundFailed, Reason: refundCancelled, AmountCents: 100},
			{ID: "re_7", Status: refundFailed, Reason: refundDisputed, AmountCents: 100},
			{ID: "re_6", Status: refundFailed, Reason: refundLowBalance, AmountCents: 100},
			{ID: "re_5", Status: refundFailed, Reason: refundCardUnavailable, AmountCents: 100},
			{ID: "re_4", Status: refundHeld, Reason: refundProcessing, AmountCents: 100},
			{ID: "re_3", Status: refundHeld, Reason: refundProcessing, AmountCents: 100},
			{ID: "re_2", Status: refundHeld, Reason: refundLowBalance, AmountCents: 100},
			{ID: "re_1", RequestID: "refund-1", Status: refundSucceeded, AmountCents: 1500},
		}; !slices.Equal(refunds, want) {
			t.Errorf("refunds = %+v", refunds)
		}
		if want := []string{"GET /v1/checkout/sessions/cs_1", "POST /v1/refunds", "GET /v1/checkout/sessions/cs_1", "GET /v1/refunds"}; !slices.Equal(asked, want) {
			t.Errorf("asked %v", asked)
		}
	}
}

// Only a clear refusal may close a request. After anything else the refund may exist.
func TestStripeRefundRefusals(t *testing.T) {
	for reply, want := range map[string]struct {
		status  int
		account string
		reason  string
	}{
		`{"error":{"type":"invalid_request_error","code":"charge_disputed"}}`:           {400, "", refundDisputed},
		`{"error":{"type":"invalid_request_error","code":"charge_already_refunded"}}`:   {400, "", refundAlreadyMade},
		`{"error":{"type":"invalid_request_error","param":"amount"}}`:                   {400, "", refundPartlyMade},
		`{"error":{"type":"invalid_request_error"}}`:                                    {400, "", refundRefused},
		`{"error":{"type":"invalid_request_error","code":"account_invalid"}}`:           {403, "acct_1", refundAccountGone},
		`{"error":{"type":"invalid_request_error","code":"more_permissions_required"}}`: {403, "acct_1", refundRefused},
		`{"error":{"type":"idempotency_error","code":"idempotency_key_in_use"}}`:        {409, "", ""},
		`{"error":{"type":"invalid_request_error","code":"rate_limit"}}`:                {429, "", ""},
		`{"error":{"type":"api_error"}}`:                                                {500, "", ""},
		`not JSON`:                                                                      {502, "", ""},
	} {
		provider := stripeProviderFor(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				_, _ = fmt.Fprint(w, `{"id":"cs_1","object":"checkout.session","payment_intent":"pi_1"}`)
				return
			}
			w.WriteHeader(want.status)
			_, _ = fmt.Fprint(w, reply)
		})
		err := provider.RefundCheckout(t.Context(), refundRequest{RefundID: "refund-1", AccountID: want.account, SessionID: "cs_1", AmountCents: 1500})
		var refusal refundRefusal
		errors.As(err, &refusal)
		if err == nil || string(refusal) != want.reason {
			t.Errorf("%d %s: %v, want reason %q", want.status, reply, err, want.reason)
		}
	}
}
