package app

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stripe/stripe-go/v85"
)

func TestOperatorStatusNamesWhatIsStuck(t *testing.T) {
	r := newRefundFixture(t)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := r.app.db.Exec(t.Context(), query, args...); err != nil {
			t.Fatal(err)
		}
	}
	counts := func() map[string]int {
		t.Helper()
		status, err := RunOperatorStatus(t.Context(), r.app.db)
		if err != nil {
			t.Fatal(err)
		}
		found := map[string]int{}
		for _, problem := range status.Problems {
			if problem.Oldest.IsZero() {
				t.Fatalf("no time: %+v", problem)
			}
			found[problem.Check] = problem.Count
		}
		return found
	}
	before := counts()
	// expect says how many more rows each check reports than before the test.
	expect := func(when string, added map[string]int) {
		t.Helper()
		now := counts()
		for _, check := range operatorChecks {
			if got := now[check.name] - before[check.name]; got != added[check.name] {
				t.Errorf("%s: %s = %d more, want %d", when, check.name, got, added[check.name])
			}
		}
	}

	// All of this is normal for a few minutes.
	mail := r.email("stuck")
	exec(`insert into email_outbox (recipient_email, subject, body, related_type, delivery_status) values ($1, 'private subject', '', 'test', 'pending'), ($1, '', '', 'test', 'held'), ($1, '', '', 'test', 'accepted')`, mail)
	exec(`insert into announcements (workspace_id, subject, body, status, scheduled_for) values ($1, 's', 'b', 'scheduled', now() - interval '5 minutes')`, r.workspaceID)
	pending, session := insertPendingStripeTicket(t, r.lifecycleFixture, r.eventID, r.email("slow"), "Slow Guest", testStripeSessionID(t, "cs_slow"))
	exec(`insert into payment_checkout_attempts (ticket_id, provider, provider_idempotency_key, status, provider_session_id, hold_expires_at) values ($1, 'stripe', gen_random_uuid()::text, 'ready', $2, now() - interval '5 minutes')`, pending, session)
	r.provider.next = paymentRefund{Status: refundHeld, Reason: "low_balance"}
	r.refund(r.ownerCookie, http.StatusOK)
	exec(`insert into ticket_refunds (ticket_id, amount_cents, status) values ($1, 1500, 'requested')`, pending)
	exec(`insert into atproto_oauth_revocations (did, session_id, payload_ciphertext) values ('did:plc:stuck', $1, '\x00')`, mail)
	expect("at first", nil)

	exec(`update email_outbox set next_attempt_at = now() - interval '1 hour' where recipient_email = $1`, mail)
	exec(`update announcements set scheduled_for = now() - interval '1 hour' where workspace_id = $1`, r.workspaceID)
	exec(`update payment_checkout_attempts set hold_expires_at = now() - interval '1 hour' where ticket_id = $1`, pending)
	exec(`update ticket_refunds set created_at = now() - interval '4 days' where ticket_id in ($1, $2)`, pending, r.ticketID)
	exec(`update atproto_oauth_revocations set created_at = now() - interval '2 hours' where session_id = $1`, mail)
	r.send(r.notice(stripe.EventTypeChargeDisputeCreated, r.paymentID))
	stuck := map[string]int{"mail_waiting": 1, "announcement_waiting": 1, "checkout_unsettled": 1, "refund_unanswered": 1, "refund_held": 1, "payment_problem": 1, "unlink_waiting": 1}
	expect("later", stuck)

	// A worker that holds a message is at work; one that lost it is not.
	exec(`update email_outbox set delivery_status = 'leased', lease_token = gen_random_uuid(), lease_until = now() + interval '1 minute' where recipient_email = $1 and delivery_status = 'pending'`, mail)
	stuck["mail_waiting"] = 0
	expect("while it is sent", stuck)
	exec(`update email_outbox set delivery_status = 'quarantined', lease_token = null, lease_until = null where recipient_email = $1 and delivery_status = 'leased'`, mail)
	stuck["mail_given_up"] = 1
	expect("after it was given up", stuck)

	// The report may go to a chat or a log, so it says how many and never who.
	status, err := RunOperatorStatus(t.Context(), r.app.db)
	if err != nil {
		t.Fatal(err)
	}
	report, err := json.Marshal(status)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{mail, "private subject", pending, r.ticketID, r.eventID, "did:plc"} {
		if strings.Contains(string(report), private) {
			t.Errorf("report names %q: %s", private, report)
		}
	}
}
