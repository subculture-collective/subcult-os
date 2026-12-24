package app

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stripe/stripe-go/v85"
)

// statusFixture returns a function that runs a statement, and one that says how many
// rows each check reports.
func statusFixture(t *testing.T, app *App) (exec func(query string, args ...any), expect func(when string, want map[string]int)) {
	t.Helper()
	app.config.ATProjectionEnabled = true
	exec = func(query string, args ...any) {
		t.Helper()
		if _, err := app.db.Exec(t.Context(), query, args...); err != nil {
			t.Fatal(err)
		}
	}
	counts := func() map[string]int {
		t.Helper()
		status, err := RunOperatorStatus(t.Context(), app.config, app.db)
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
	expect = func(when string, want map[string]int) {
		t.Helper()
		now := counts()
		for _, check := range operatorChecks {
			if now[check.name] != want[check.name] {
				t.Errorf("%s: %s = %d, want %d", when, check.name, now[check.name], want[check.name])
			}
		}
	}
	return exec, expect
}

func TestOperatorStatusNamesWhatIsStuck(t *testing.T) {
	r := newRefundFixture(t)
	exec, expect := statusFixture(t, r.app)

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
	status, err := RunOperatorStatus(t.Context(), r.app.config, r.app.db)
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

func TestOperatorStatusNamesAnnouncementsThatOthersDeliver(t *testing.T) {
	stages := func(t *testing.T, app *App, table string) {
		exec, expect := statusFixture(t, app)
		set := func(change string) {
			t.Helper()
			exec(`update ` + table + ` set ` + change)
		}
		set(`next_attempt_at = now() - interval '5 minutes'`)
		expect("due", nil)
		set(`next_attempt_at = now() - interval '1 hour'`)
		expect("overdue", map[string]int{"announcement_waiting": 1})
		set(`status = 'sending', lease_expires_at = now() + interval '1 minute'`)
		expect("being sent", nil)
		for _, status := range []string{"rejected", "uncertain", "failed"} {
			set(`status = '` + status + `', lease_expires_at = null`)
			expect(status, map[string]int{"announcement_undelivered": 1})
		}
		set(`updated_at = now() - interval '3 days'`)
		expect("long ago", nil)
	}
	t.Run("listmonk", func(t *testing.T) {
		fx := newListmonkFixture(t)
		fx.grant(t, fx.email("reader"), syntheticDisclosure)
		fx.dispatch(t)
		stages(t, fx.app, "announcement_listmonk_deliveries")
	})
	t.Run("backline", func(t *testing.T) {
		fx := newBacklineHandoffFixture(t)
		id := fx.scheduledAnnouncement(t)
		postJSON(t, fx.app, fx.ownerCookie, fx.path("/announcements/"+id+"/backline-handoff"), map[string]any{"bindingId": fx.bindingID}, http.StatusCreated)
		stages(t, fx.app, "announcement_channel_handoffs")

		// Backline took the announcement and could not post it.
		exec, expect := statusFixture(t, fx.app)
		exec(`update announcement_channel_handoffs set status = 'accepted', delivery_outcome = 'failed', updated_at = now()`)
		expect("not posted", map[string]int{"announcement_undelivered": 1})
	})
}

func TestOperatorStatusNamesManyFailedSignIns(t *testing.T) {
	fx := newLifecycleFixture(t)
	exec, expect := statusFixture(t, fx.app)
	fail := `insert into auth_audit_events (event_type) select 'login_failed' from generate_series(1, $1)`
	exec(fail, 49)
	expect("with 49", nil)
	exec(fail, 1)
	expect("with 50", map[string]int{"sign_in_failures": 50})
	exec(`update auth_audit_events set created_at = now() - interval '61 minutes'`)
	expect("an hour later", nil)
}

func TestOperatorStatusNamesAProjectionThatIsBehind(t *testing.T) {
	fx := newLifecycleFixture(t)
	exec, expect := statusFixture(t, fx.app)
	heard := func(ago time.Duration) {
		t.Helper()
		exec(`insert into at_projection_cursor (source_name, cursor) values ($1, $2) on conflict (source_name) do update set cursor = excluded.cursor`,
			ProjectionSourceName, strconv.FormatInt(time.Now().Add(-ago).UnixMicro(), 10))
	}
	heard(50 * time.Minute)
	expect("with a recent event", nil)
	heard(70 * time.Minute)
	expect("with an old event", map[string]int{"projection_behind": 1})
	fx.app.config.ATProjectionEnabled = false
	expect("while it is off", nil)
}
