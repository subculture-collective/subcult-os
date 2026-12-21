package app

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"testing"

	mailprovider "git.subcult.tv/PatrickFanella/subcult-os/internal/mail"
	"github.com/stripe/stripe-go/v85"
)

// TestEveryQueuedEmailReachesTheProvider performs one action per kind of mail
// with delivery on. Each must be claimed and sent, so a new kind that cannot be
// delivered fails here. TestNotificationEmailsReachTheProviderOnce covers each
// notification separately.
func TestEveryQueuedEmailReachesTheProvider(t *testing.T) {
	fx, eventID, _, previewPath := noticePreviewFixture(t)
	fx.app.config.MailDeliveryEnabled = true
	fx.app.config.MailFrom = "notify@example.test"
	fx.app.config.MailReplyTo = "reply@example.test"
	workspacePath := "/api/workspaces/" + fx.workspaceID
	ctx := t.Context()

	postJSON(t, fx.app, nil, "/api/auth/signup", map[string]any{"email": fx.email("unverified"), "password": "secret1234", "displayName": "Unverified"}, http.StatusAccepted)
	signupAndVerifyCookie(t, fx.app, fx.email("new"), "New")
	postJSON(t, fx.app, nil, "/api/auth/recovery/request", map[string]any{"email": fx.email("new")}, http.StatusAccepted)
	postJSON(t, fx.app, fx.ownerCookie, workspacePath+"/invitations", map[string]any{"email": fx.email("invited")}, http.StatusOK)
	postJSON(t, fx.app, fx.ownerCookie, workspacePath+"/consent-grants", map[string]any{
		"channel": "email", "recipientAddress": fx.email("asked"), "purpose": "announcement",
		"disclosureVersion": "v1", "source": "operator_recorded",
	}, http.StatusOK)

	freeID := mustString(t, createEvent(t, fx, "Free Night", 5), "id")
	slug := mustString(t, publishEvent(t, fx, freeID), "publicSlug")
	postJSON(t, fx.app, nil, "/api/public/events/"+slug+"/reservations", map[string]any{"email": fx.email("guest"), "displayName": "Guest"}, http.StatusOK)

	paidID := mustString(t, createEventWithPricing(t, fx, "Paid Night", 2, "fixed", 1500, "usd"), "id")
	ticketID, sessionID := insertPendingStripeTicket(t, fx, paidID, fx.email("buyer"), "Buyer", testStripeSessionID(t, "cs_every_kind"))
	paid := stripeCheckoutSessionEvent(t, stripe.EventTypeCheckoutSessionCompleted, testStripeEventID(t, "evt_every_kind"), sessionID, ticketID, paidID, stripe.CheckoutSessionPaymentStatusPaid, 1500, "usd")
	if err := fx.app.processStripeWebhookEvent(ctx, paid); err != nil {
		t.Fatal(err)
	}

	tx, err := fx.app.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if queued, err := fx.app.enqueueNotification(ctx, tx, enqueueNotificationParams{
		WorkspaceID: fx.workspaceID, EventID: eventID, RecipientEmail: fx.email("crew"), NotificationType: "staffing.assignment",
		RelatedType: "event_staffing_item", IdempotencyKey: "every-kind-" + fx.suffix, Subject: "Shift", Body: "Shift", Preview: "Shift",
	}); err != nil || !queued {
		t.Fatalf("queued = %v, err = %v", queued, err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	addNoticeTicket(t, fx, eventID, fx.email("holder"))
	approveNotice(t, fx, previewPath)

	insertVerifiedAnnouncementGrant(t, fx, fx.email("subscriber"))
	draftDueAnnouncement(t, fx)
	if report, err := RunAnnouncementDispatch(ctx, fx.app.config, fx.app.db, 1); err != nil || report.RecipientsEnqueued != 1 {
		t.Fatalf("announcement report = %+v, err = %v", report, err)
	}

	sent := map[string]bool{}
	report, err := fx.app.processEmailDeliveries(ctx, func(_ context.Context, m mailprovider.Message) (string, error) {
		sent[m.To] = true
		return "provider-" + m.ID, nil
	}, 100)
	if err != nil || report.Accepted != report.Attempted {
		t.Fatalf("report = %+v, err = %v", report, err)
	}
	want := []string{"asked", "buyer", "crew", "guest", "holder", "invited", "new", "subscriber", "unverified"}
	for i, name := range want {
		want[i] = fx.email(name)
	}
	slices.Sort(want)
	if got := slices.Sorted(maps.Keys(sent)); !slices.Equal(got, want) {
		t.Errorf("sent to %v, want %v", got, want)
	}

	rows, err := fx.app.db.Query(ctx, `select distinct related_type || ':' || purpose from email_outbox where delivery_status = 'accepted' order by 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var kinds []string
	for rows.Next() {
		var kind string
		if err := rows.Scan(&kind); err != nil {
			t.Fatal(err)
		}
		kinds = append(kinds, kind)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	wantKinds := []string{
		"announcement:announcement", "consent_verification:transactional", "event_staffing_item:transactional",
		"identity_recovery:transactional", "identity_verification:transactional", "lifecycle_notice:transactional",
		"ticket:transactional", "workspace_invitation:transactional",
	}
	slices.Sort(kinds)
	if !slices.Equal(kinds, wantKinds) {
		t.Errorf("accepted kinds = %v, want %v", kinds, wantKinds)
	}
}

func TestEnqueueEmailRequiresAPurpose(t *testing.T) {
	a := &App{}
	for name, tc := range map[string]struct {
		purpose string
		email   outgoingEmail
	}{
		"missing purpose":                {"", outgoingEmail{Recipient: "guest@example.test"}},
		"unknown purpose":                {"marketing", outgoingEmail{Recipient: "guest@example.test"}},
		"announcement without workspace": {consentPurposeAnnouncement, outgoingEmail{Recipient: "guest@example.test"}},
	} {
		if _, err := a.enqueueEmail(t.Context(), tc.purpose, tc.email); err == nil {
			t.Errorf("%s: queued, want an error", name)
		}
	}
}
