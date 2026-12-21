package app

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	mailprovider "git.subcult.tv/PatrickFanella/subcult-os/internal/mail"
)

// queueEachNotification performs one of every action that notifies somebody,
// each twice, and returns the notification types in the order they are first
// queued.
func queueEachNotification(t *testing.T, fx claimFixture) []string {
	t.Helper()
	holder := addClaimParticipant(t, fx, "holder", fx.roleID, "accepted")
	starts := claimClock.Add(30 * time.Hour)
	assigned := createClaimShift(t, fx, "Door", starts, starts.Add(time.Hour), 1, 1)
	added := createClaimShift(t, fx, "Bar", starts.Add(2*time.Hour), starts.Add(3*time.Hour), 2, 1)
	for range 2 {
		patchJSON(t, fx.app, fx.ownerCookie, staffingPath(fx, assigned), map[string]any{"assignedPersonId": holder.personID}, http.StatusOK)
		postJSON(t, fx.app, fx.ownerCookie, staffingPath(fx, added)+"/claims", map[string]any{"personId": holder.personID}, http.StatusOK)
	}
	// Past the release cutoff, the holder can only ask the organizer.
	fx.app.now = func() time.Time { return starts.Add(90 * time.Minute) }
	for range 2 {
		postJSON(t, fx.app, holder.cookie, claimPath(added, "release-request"), nil, http.StatusOK)
		postJSON(t, fx.app, fx.ownerCookie, "/api/workspaces/"+fx.workspaceID+"/reminders/sweep", map[string]any{"now": claimClock.Add(12 * time.Hour).Format(time.RFC3339)}, http.StatusOK)
	}
	return []string{"role_application.accepted", "staffing.assignment", "staffing.assignment", "staffing.release_request", "staffing.upcoming", "staffing.upcoming"}
}

func notificationMail(t *testing.T, fx claimFixture, status string) (types, outboxIDs []string) {
	t.Helper()
	rows, err := fx.app.db.Query(t.Context(), `
		select n.notification_type, o.id::text
		from notification_events n
		join email_outbox o on o.id = n.email_outbox_id
		where n.workspace_id = $1 and o.delivery_status = $2
		order by n.notification_type
	`, fx.workspaceID, status)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var kind, id string
		if err := rows.Scan(&kind, &id); err != nil {
			t.Fatal(err)
		}
		types, outboxIDs = append(types, kind), append(outboxIDs, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return types, outboxIDs
}

func TestNotificationEmailsReachTheProviderOnce(t *testing.T) {
	fx := newClaimFixture(t)
	fx.app.config.MailDeliveryEnabled = true
	fx.app.config.MailProvider = "brevo"
	fx.app.config.MailFrom = "notify@example.test"
	fx.app.config.MailReplyTo = "reply@example.test"
	want := queueEachNotification(t, fx)

	types, ids := notificationMail(t, fx, "pending")
	if !slices.Equal(types, want) {
		t.Fatalf("pending notifications = %v, want %v", types, want)
	}
	sent := map[string]int{}
	report, err := fx.app.processEmailDeliveries(t.Context(), func(_ context.Context, m mailprovider.Message) (string, error) {
		if m.From != "notify@example.test" || m.ReplyTo != "reply@example.test" {
			t.Fatalf("sender = %q reply-to = %q", m.From, m.ReplyTo)
		}
		sent[m.ID]++
		return "brevo:" + m.ID + "@relay.test", nil
	}, 100)
	if err != nil || report.Accepted != report.Attempted {
		t.Fatalf("report = %+v, err = %v", report, err)
	}
	for i, id := range ids {
		if sent[id] != 1 {
			t.Errorf("%s was sent %d times", types[i], sent[id])
		}
	}
}

func TestNotificationEmailsAreHeldWhileDeliveryIsDisabled(t *testing.T) {
	fx := newClaimFixture(t)
	want := queueEachNotification(t, fx)
	if types, _ := notificationMail(t, fx, "held"); !slices.Equal(types, want) {
		t.Fatalf("held notifications = %v, want %v", types, want)
	}
}
