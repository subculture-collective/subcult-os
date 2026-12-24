package app

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	mailprovider "git.subcult.tv/PatrickFanella/subcult-os/internal/mail"
)

func TestBlockedWorkspaceIsGoneForNewPeopleAndItsGuestsKeepTheirTickets(t *testing.T) {
	r := newRefundFixture(t)
	event, workspace := "/api/events/"+r.eventID, "/api/workspaces/"+r.workspaceID
	insertVerifiedAnnouncementGrant(t, r.lifecycleFixture, r.email("reader"))
	due := draftDueAnnouncement(t, r.lifecycleFixture)
	draft := mustString(t, postJSON(t, r.app, r.ownerCookie, workspace+"/announcements", map[string]any{"subject": "Next", "body": "Later"}, http.StatusOK).JSON, "id")
	exec, expectStuck := statusFixture(t, r.app)
	block := func(byID, byEvent, reason string) WorkspaceBlock {
		t.Helper()
		result, err := RunWorkspaceBlock(t.Context(), r.app.db, byID, byEvent, reason)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	pages := func(when, slug string, page int) {
		t.Helper()
		public := "/api/public/events/" + slug
		getJSON(t, r.app, nil, public, page)
		if listed := strings.Contains(string(getJSON(t, r.app, nil, "/api/public/events", http.StatusOK).Body), slug); listed != (page == http.StatusOK) {
			t.Fatalf("%s: listed in Discover = %v", when, listed)
		}
		if page == http.StatusNotFound {
			postJSON(t, r.app, nil, public+"/paid-reservations", map[string]any{"email": r.email("late"), "displayName": "Late"}, page)
		}
		getJSON(t, r.app, nil, "/api/tickets/"+r.code, http.StatusOK)
	}
	reasons := func() [2]any {
		t.Helper()
		seen := mustObject(t, getJSON(t, r.app, r.ownerCookie, event, http.StatusOK).JSON)
		if (seen["publicUrl"] == nil) != (seen["hiddenReason"] != nil) {
			t.Fatalf("the workspace gets the address of a hidden page: %v", seen)
		}
		return [2]any{mustObject(t, getJSON(t, r.app, r.ownerCookie, workspace, http.StatusOK).JSON)["blockedReason"], seen["hiddenReason"]}
	}
	// reach expects one status from everything that writes to people outside the workspace.
	reach := func(want int) {
		t.Helper()
		for path, body := range map[string]map[string]any{
			"/invitations":                          {"email": r.email("new"), "role": "crew"},
			"/consent-grants":                       {"channel": "email", "recipientAddress": r.email("subscriber"), "purpose": "announcement", "disclosureVersion": "test-v1", "source": "operator_recorded"},
			"/announcements/" + draft + "/schedule": {"scheduledFor": "2100-01-01T00:00:00Z"},
		} {
			response := postJSON(t, r.app, r.ownerCookie, workspace+path, body, want)
			if want == http.StatusConflict && !strings.Contains(string(response.Body), "blocked this workspace: Sells tickets for shows that do not exist.") {
				t.Errorf("%s = %s", path, response.Body)
			}
		}
	}
	dispatched := func() int {
		t.Helper()
		report, err := RunAnnouncementDispatch(t.Context(), r.app.config, r.app.db, 1)
		if err != nil {
			t.Fatal(err)
		}
		return report.RecipientsEnqueued
	}

	pages("before", r.slug, http.StatusOK)
	if seen := reasons(); seen != [2]any{nil, nil} {
		t.Fatalf("reasons before = %v", seen)
	}

	blocked := block("", "http://public.test/e/"+r.slug, " Sells tickets for shows that do not exist. ")
	if !blocked.Changed || blocked.ID != r.workspaceID || *blocked.BlockedReason != "Sells tickets for shows that do not exist." {
		t.Fatalf("blocked = %+v", blocked)
	}
	if block(r.workspaceID, "", "Sells tickets for shows that do not exist.").Changed {
		t.Fatal("the same reason again changed something")
	}
	pages("blocked", r.slug, http.StatusNotFound)
	if seen := reasons(); seen != [2]any{*blocked.BlockedReason, *blocked.BlockedReason} {
		t.Fatalf("reasons = %v", seen)
	}

	// A new show does not get a page either, and neither does another workspace.
	second := mustString(t, createEvent(t, r.lifecycleFixture, "Second Market", 5), "id")
	pages("published while blocked", mustString(t, publishEvent(t, r.lifecycleFixture, second), "publicSlug"), http.StatusNotFound)
	postJSON(t, r.app, r.ownerCookie, "/api/workspaces", map[string]any{"name": "Fresh Start"}, http.StatusConflict)
	postJSON(t, r.app, r.memberCookie, "/api/workspaces", map[string]any{"name": "Somebody Else"}, http.StatusOK)

	// It writes to nobody new, also not with what it had planned. That is no fault to report.
	reach(http.StatusConflict)
	exec(`update announcements set scheduled_for = now() - interval '1 hour' where id = $1`, due)
	if sent := dispatched(); sent != 0 {
		t.Fatalf("a blocked workspace wrote to %d people", sent)
	}
	expectStuck("while blocked", nil)

	// Showing one page does not get around the block.
	shown, err := RunEventHide(t.Context(), r.app.db, r.eventID, "")
	if err != nil || shown.Changed || !shown.WorkspaceBlocked {
		t.Fatalf("shown = %+v, %v", shown, err)
	}

	// Guests can still come in and get their money back.
	postJSON(t, r.app, r.memberCookie, event+"/door/check-ins", map[string]any{"code": r.code}, http.StatusOK)
	r.refund(r.ownerCookie, http.StatusOK)
	postJSON(t, r.app, r.ownerCookie, event+"/cancel", map[string]any{}, http.StatusOK)

	if lifted := block("", r.eventID, ""); !lifted.Changed || lifted.BlockedReason != nil || block(r.workspaceID, "", "").Changed {
		t.Fatalf("lifted = %+v", lifted)
	}
	if seen := reasons(); seen != [2]any{nil, nil} {
		t.Fatalf("reasons after = %v", seen)
	}
	reach(http.StatusOK)
	if sent := dispatched(); sent != 1 {
		t.Fatalf("after the block was lifted, %d people got the announcement", sent)
	}
	postJSON(t, r.app, r.ownerCookie, "/api/workspaces", map[string]any{"name": "Fresh Start"}, http.StatusOK)

	var entries []string
	if err := r.app.db.QueryRow(t.Context(), `
		select array_agg(action || ':' || coalesce(metadata->>'reason', '') || ':' || (actor_person_id is null) order by created_at)
		from audit_entries where subject_id = $1 and action in ('workspace.blocked', 'workspace.unblocked')
	`, r.workspaceID).Scan(&entries); err != nil {
		t.Fatal(err)
	}
	if want := []string{"workspace.blocked:Sells tickets for shows that do not exist.:true", "workspace.unblocked::true"}; !slices.Equal(entries, want) {
		t.Fatalf("audit entries = %q", entries)
	}
}

// An announcement to many people takes a while. A block stops the part that is not out yet.
func TestBlockStopsAnAnnouncementThatIsOnItsWay(t *testing.T) {
	// deliver counts what goes out. The one message has already waited for an hour.
	check := func(t *testing.T, fx lifecycleFixture, table string, deliver func() int) {
		exec, expectStuck := statusFixture(t, fx.app)
		exec(`update ` + table + ` set next_attempt_at = now() - interval '1 hour'`)
		if _, err := RunWorkspaceBlock(t.Context(), fx.app.db, fx.workspaceID, "", "Sends unwanted messages."); err != nil {
			t.Fatal(err)
		}
		if sent := deliver(); sent != 0 {
			t.Fatalf("a blocked workspace wrote to %d people", sent)
		}
		expectStuck("while blocked", nil)
		if _, err := RunWorkspaceBlock(t.Context(), fx.app.db, fx.workspaceID, "", ""); err != nil {
			t.Fatal(err)
		}
		if sent := deliver(); sent != 1 {
			t.Fatalf("after the block was lifted, %d people got the announcement", sent)
		}
	}
	t.Run("email", func(t *testing.T) {
		fx := consentDeliveryFixture(t)
		insertVerifiedAnnouncementGrant(t, fx, fx.email("reader"))
		draftDueAnnouncement(t, fx)
		if report, err := RunAnnouncementDispatch(t.Context(), fx.app.config, fx.app.db, 1); err != nil || report.RecipientsEnqueued != 1 {
			t.Fatalf("dispatch = %+v, %v", report, err)
		}
		check(t, fx, "email_outbox", func() int {
			report, err := fx.app.processEmailDeliveries(t.Context(), func(_ context.Context, m mailprovider.Message) (string, error) { return m.ID, nil }, 10)
			if err != nil {
				t.Fatal(err)
			}
			return report.Accepted
		})
	})
	t.Run("listmonk", func(t *testing.T) {
		fx := newListmonkFixture(t)
		fx.grant(t, fx.email("reader"), syntheticDisclosure)
		fx.dispatch(t)
		check(t, fx.lifecycleFixture, "announcement_listmonk_deliveries", func() int { return fx.relay(t).Accepted })
	})
}

func TestBlockIsNoneOfAStrangersBusiness(t *testing.T) {
	fx := newLifecycleFixture(t)
	if _, err := RunWorkspaceBlock(t.Context(), fx.app.db, fx.workspaceID, "", "Reported by a neighbour."); err != nil {
		t.Fatal(err)
	}
	stranger := signupAndVerifyCookie(t, fx.app, fx.email("stranger"), "Stranger")
	for path, body := range map[string]map[string]any{
		"/invitations":    {"email": fx.email("new"), "role": "crew"},
		"/consent-grants": {"channel": "email", "recipientAddress": fx.email("subscriber"), "purpose": "announcement", "disclosureVersion": "test-v1", "source": "operator_recorded"},
	} {
		response := postJSON(t, fx.app, stranger, "/api/workspaces/"+fx.workspaceID+path, body, http.StatusForbidden)
		if strings.Contains(string(response.Body), "neighbour") {
			t.Errorf("%s = %s", path, response.Body)
		}
	}
}

func TestWorkspaceBlockRefusesWhatItCannotDo(t *testing.T) {
	fx := newLifecycleFixture(t)
	for _, tc := range []struct{ workspace, event, reason, want string }{
		{"not-an-id", "", "x", "no workspace has the ID"},
		{"", "https://public.test/e/another-show", "x", "no event has the address"},
		{fx.workspaceID, "", strings.Repeat("é", 501), "500 characters or fewer"},
	} {
		if _, err := RunWorkspaceBlock(t.Context(), fx.app.db, tc.workspace, tc.event, tc.reason); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("RunWorkspaceBlock(%q, %q) = %v, want %q", tc.workspace, tc.event, err, tc.want)
		}
	}
}
