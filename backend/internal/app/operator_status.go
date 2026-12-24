package app

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// OperatorStatus says what the person who runs the site has to look at. It holds
// counts and times only: never an address, a name, an ID or a message.
type OperatorStatus struct {
	Problems []OperatorProblem `json:"problems"`
}

type OperatorProblem struct {
	// Check names an entry of docs/runbooks/operator-alerts.md.
	Check  string    `json:"check"`
	Count  int       `json:"count"`
	Oldest time.Time `json:"oldest"`
}

// operatorChecks each select, per stuck row, the time since when it has waited.
// The limits leave room for the retries that the app and its workers do alone.
var operatorChecks = []struct{ name, query string }{
	{"mail_waiting", `
		select next_attempt_at from email_outbox
		where delivery_status in ('pending', 'leased') and not ` + waitsForBlockSQL + `
		  and greatest(next_attempt_at, lease_until) < now() - interval '15 minutes'`},
	// A sign-in or recovery link that its owner no longer needs is given up as well.
	{"mail_given_up", `
		select created_at from email_outbox e
		where delivery_status in ('failed', 'quarantined') and created_at > now() - interval '2 days' and not ` + waitsForBlockSQL + `
		  and not exists (select 1 from identity_challenges c where c.id = e.related_id and c.consumed_at is not null)`},
	{"announcement_waiting", `
		select scheduled_for from announcements
		where status in ('scheduled', 'dispatching') and scheduled_for < now() - interval '15 minutes'
		  and not ` + inBlockedWorkspaceSQL("workspace_id") + `
		union all
		select next_attempt_at from announcement_channel_handoffs
		where status in ('pending', 'sending')
		  and greatest(next_attempt_at, lease_expires_at) < now() - interval '15 minutes'
		union all
		select next_attempt_at from announcement_listmonk_deliveries
		where status in ('pending', 'sending') and not ` + inBlockedWorkspaceSQL("workspace_id") + `
		  and greatest(next_attempt_at, lease_expires_at) < now() - interval '15 minutes'`},
	// Nothing sends these again until an organizer asks for it.
	{"announcement_undelivered", `
		select updated_at from announcement_channel_handoffs
		where (status in ('rejected', 'uncertain', 'failed') or delivery_outcome in ('uncertain', 'failed'))
		  and updated_at > now() - interval '2 days'
		union all
		select updated_at from announcement_listmonk_deliveries
		where status in ('rejected', 'uncertain', 'failed') and updated_at > now() - interval '2 days'`},
	// Checkouts with a payment problem are counted there.
	{"checkout_unsettled", `
		select a.hold_expires_at from payment_checkout_attempts a join tickets t on t.id = a.ticket_id
		where t.payment_status = 'pending' and a.status in ('creating', 'unknown', 'ready')
		  and a.hold_expires_at < now() - interval '30 minutes'
		  and not exists (select 1 from payment_webhook_events e where e.id = a.provider_session_id)`},
	{"refund_unanswered", `
		select created_at from ticket_refunds
		where status = 'requested' and created_at < now() - interval '30 minutes'`},
	{"refund_held", `
		select created_at from ticket_refunds
		where status = 'held' and created_at < now() - interval '3 days'`},
	{"payment_problem", `
		select processed_at from payment_webhook_events
		where outcome = 'anomalous' and processed_at > now() - interval '7 days'`},
	{"unlink_waiting", `
		select created_at from atproto_oauth_revocations
		where status = 'quarantined' and updated_at > now() - interval '7 days'
		   or status in ('pending', 'leased') and created_at < now() - interval '1 hour'`},
	// One account takes at most 30 in an hour from addresses it does not know, so
	// this many means that someone tries several accounts.
	{"sign_in_failures", `
		select created_at from (
			select created_at, count(*) over () as failures from auth_audit_events
			where event_type = 'login_failed' and created_at > now() - interval '1 hour') recent
		where failures >= 50`},
	// The cursor is the time of the last event that was stored, in microseconds.
	{projectionCheck, `
		select heard from (
			select case when cursor ~ '^[0-9]{1,18}$' then to_timestamp(cursor::bigint / 1000000.0) else updated_at end
			from at_projection_cursor where source_name = '` + ProjectionSourceName + `') stream(heard)
		where heard < now() - interval '1 hour'`},
}

// projectionCheck is left out while the projection is switched off.
const projectionCheck = "projection_behind"

// RunOperatorStatus only reads. It fails when it cannot tell, for example because
// the database has another schema than this binary.
func RunOperatorStatus(ctx context.Context, config Config, db *pgxpool.Pool) (OperatorStatus, error) {
	status := OperatorStatus{Problems: []OperatorProblem{}}
	if db == nil {
		return status, errors.New("operator status requires a database")
	}
	if version, err := CurrentSchemaVersion(ctx, db); err != nil || version != minimumSchemaVersion {
		return status, errors.New("operator status requires current migrations")
	}
	for _, check := range operatorChecks {
		if check.name == projectionCheck && !config.ATProjectionEnabled {
			continue
		}
		problem := OperatorProblem{Check: check.name}
		var oldest *time.Time
		if err := db.QueryRow(ctx, `select count(*), min(since) from (`+check.query+`) stuck(since)`).Scan(&problem.Count, &oldest); err != nil {
			return status, errors.New("operator status could not check " + check.name)
		}
		if oldest != nil {
			problem.Oldest = oldest.UTC().Truncate(time.Second)
			status.Problems = append(status.Problems, problem)
		}
	}
	return status, nil
}
