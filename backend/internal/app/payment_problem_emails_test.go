package app

import (
	"strings"
	"testing"

	"github.com/stripe/stripe-go/v85"
)

func TestPaymentProblemAdviceOnlyWhenSomeoneHasToAct(t *testing.T) {
	paid := int64(1500)
	for _, tc := range []struct {
		reason   string
		received *int64
		says     string
	}{
		{"disputed", &paid, "deadline"},
		{"refund_failed", &paid, "refund failed"},
		{"account_disconnected", nil, "disconnected"},
		{"paid_after_release", &paid, "no ticket"},
		{"event_closed", &paid, "closed"},
		{"amount_mismatch", &paid, "could not match"},
		{"unknown_ticket", &paid, "could not match"},
		{"unknown_ticket", nil, ""},
		{"event_closed", nil, ""},
		{"payment_not_paid", nil, ""},
		{"payment_tuple_mismatch", nil, ""},
		{"partly_refunded", &paid, ""},
		{"refunded_after_close", &paid, ""},
	} {
		got := paymentProblemAdvice(tc.reason, tc.received)
		if (got == "") != (tc.says == "") || !strings.Contains(got, tc.says) {
			t.Errorf("%s, money received %v: %q", tc.reason, tc.received != nil, got)
		}
	}
}

func TestPaymentProblemIsEmailedToPeopleWhoHandleMoney(t *testing.T) {
	r := newRefundFixture(t)
	_, memberID := memberIdentity(t, r.lifecycleFixture)
	member := func(set string) {
		t.Helper()
		if _, err := r.app.db.Exec(t.Context(), `update workspace_members set `+set+` where id = $1`, memberID); err != nil {
			t.Fatal(err)
		}
	}
	bodies := func(recipient string) []string {
		t.Helper()
		var bodies []string
		if err := r.app.db.QueryRow(t.Context(), `
			select coalesce(array_agg(subject || E'\n' || body order by created_at), '{}') from email_outbox
			where related_type = 'payment_problem' and related_id = $1 and recipient_email = $2 and purpose = 'transactional'
		`, r.eventID, r.email(recipient)).Scan(&bodies); err != nil {
			t.Fatal(err)
		}
		return bodies
	}

	member(`role = 'finance'`)
	dispute := r.notice(stripe.EventTypeChargeDisputeCreated, r.paymentID)
	for range 2 { // Stripe can deliver the same notice twice.
		r.send(dispute)
	}
	for _, recipient := range []string{"owner", "member"} {
		got := bodies(recipient)
		if len(got) != 1 {
			t.Fatalf("%s has %d emails: %q", recipient, len(got), got)
		}
		for _, want := range []string{"Payment problem: Night Market\n", "disputed", "/events/" + r.eventID + "\n", dispute.ID} {
			if !strings.Contains(got[0], want) {
				t.Errorf("%s: email lacks %q: %s", recipient, want, got[0])
			}
		}
		for _, private := range []string{"Refund Guest", r.email("buyer"), r.code, r.sessionID, r.paymentID} {
			if strings.Contains(got[0], private) {
				t.Errorf("%s: email exposes %q: %s", recipient, private, got[0])
			}
		}
	}

	// Only the owner may handle money in each of these cases.
	sent := 1
	for _, set := range []string{
		`role = 'organizer'`, `role = 'door'`, `role = 'crew'`,
		`role = 'finance', expires_at = now() - interval '1 minute'`,
		`role = 'finance', expires_at = null, revoked_at = now()`,
		`role = 'finance', revoked_at = null, removed_at = now()`,
	} {
		member(set)
		r.send(r.notice(stripe.EventTypeChargeDisputeCreated, r.paymentID))
		sent++
		if owner, other := len(bodies("owner")), len(bodies("member")); owner != sent || other != 1 {
			t.Fatalf("%s: owner has %d emails, want %d; member has %d, want 1", set, owner, sent, other)
		}
	}

	// Someone made this refund on purpose. It is listed, and emailed to nobody.
	r.inStripe(500)
	r.send(r.notice(stripe.EventTypeChargeRefunded, r.paymentID))
	if problems, body := paymentProblems(t, r.lifecycleFixture, r.eventID); len(problems) != sent+1 {
		t.Fatalf("problems = %s", body)
	}
	if got := len(bodies("owner")); got != sent {
		t.Fatalf("a partial refund was emailed: %d emails", got)
	}
}
