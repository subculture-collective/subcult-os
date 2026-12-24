package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// emailBodies returns what one address was sent about a kind of record, oldest first.
func emailBodies(t *testing.T, a *App, recipient, relatedType string) []string {
	t.Helper()
	rows, err := a.db.Query(t.Context(), `
		select subject || E'\n' || body from email_outbox where recipient_email = $1 and related_type = $2 order by created_at
	`, recipient, relatedType)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var bodies []string
	for rows.Next() {
		var body string
		if err := rows.Scan(&body); err != nil {
			t.Fatal(err)
		}
		bodies = append(bodies, body)
	}
	return bodies
}

func pendingInvitations(t *testing.T, a *App, cookie *http.Cookie) []pendingInvitationDTO {
	t.Helper()
	var me CurrentUserDTO
	if err := json.Unmarshal([]byte(getJSON(t, a, cookie, "/api/me", http.StatusOK).Body), &me); err != nil {
		t.Fatal(err)
	}
	return me.Invitations
}

func mustContain(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Fatalf("%q is missing in:\n%s", part, text)
		}
	}
}

// A volunteer who only filled in the public form gets from there to a shift: accepted and
// invited in one step, a new account, the workspace, and the shift.
func TestVolunteerGetsFromThePublicFormToAShift(t *testing.T) {
	fx := newClaimFixture(t)
	email := fx.email("volunteer")
	starts := claimClock.Add(48 * time.Hour)
	shiftID := createClaimShift(t, fx, "Coat check", starts, starts.Add(2*time.Hour), 5, 1)
	assignedID := createClaimShift(t, fx, "Load out", starts.Add(3*time.Hour), starts.Add(4*time.Hour), 1, 1)

	applied := postJSON(t, fx.app, nil, "/api/public/events/"+fx.slug+"/role-applications", map[string]any{
		"roleId": fx.roleID, "applicantName": "Vera", "applicantEmail": email,
	}, http.StatusOK)
	if _, told := mustObject(t, applied.JSON)["access"]; told {
		t.Fatalf("the public form says who is a member: %s", applied.Body)
	}
	reviewPath := "/api/events/" + fx.eventID + "/role-applications/" + mustString(t, applied.JSON, "id")
	review := patchJSON(t, fx.app, fx.ownerCookie, reviewPath, map[string]any{"status": "accepted", "invite": true}, http.StatusOK)
	if mustString(t, review.JSON, "access") != "invited" {
		t.Fatalf("review = %s", review.Body)
	}
	patchJSON(t, fx.app, fx.ownerCookie, "/api/events/"+fx.eventID+"/staffing/"+assignedID, map[string]any{"assignedApplicationId": mustString(t, applied.JSON, "id")}, http.StatusOK)

	// One email says it all, and its link works outside the site.
	if sent := emailBodies(t, fx.app, email, "workspace_invitation"); len(sent) != 0 {
		t.Fatalf("a second email was sent: %q", sent)
	}
	sent := emailBodies(t, fx.app, email, "event_role_application")
	if len(sent) != 1 {
		t.Fatalf("emails = %q", sent)
	}
	mustContain(t, sent[0], "Your application for Volunteer at Shift Claim Event was accepted.", "join Signal Collective", "\nhttp://public.test/invite/", email)

	// They sign up without opening that link and find the invitation all the same.
	cookie := signupAndVerifyCookie(t, fx.app, email, "Vera")
	open := pendingInvitations(t, fx.app, cookie)
	if len(open) != 1 || open[0].WorkspaceName != "Signal Collective" || open[0].Role != roleParticipant || open[0].InvitedBy == nil || *open[0].InvitedBy != "Owner" {
		t.Fatalf("open invitations = %#v", open)
	}
	joined := postJSON(t, fx.app, cookie, "/api/me/invitations/"+open[0].ID+"/accept", nil, http.StatusOK)
	if mustString(t, joined.JSON, "id") != fx.workspaceID || mustString(t, joined.JSON, "role") != roleParticipant {
		t.Fatalf("joined = %s", joined.Body)
	}
	if left := pendingInvitations(t, fx.app, cookie); len(left) != 0 {
		t.Fatalf("invitations after joining = %#v", left)
	}

	volunteer := claimParticipant{cookie: cookie, email: email, name: "Vera"}
	if _, listed := openShift(t, fx, volunteer, shiftID); !listed {
		t.Fatal("the volunteer does not see the shift")
	}
	postJSON(t, fx.app, cookie, claimPath(shiftID, "claim"), nil, http.StatusOK)
	var held []string
	for _, assignment := range getParticipantPortal(t, fx.app, cookie, http.StatusOK).Assignments {
		held = append(held, assignment.StaffingItemID)
	}
	if !slices.Equal(held, []string{shiftID, assignedID}) {
		t.Fatalf("shifts in the portal = %v, want the claimed %s and the assigned %s", held, shiftID, assignedID)
	}

	// The next message can point to the portal.
	patchJSON(t, fx.app, fx.ownerCookie, reviewPath, map[string]any{"status": "waitlisted"}, http.StatusOK)
	var listed []eventRoleApplicationDTO
	if err := json.Unmarshal([]byte(getJSON(t, fx.app, fx.ownerCookie, "/api/events/"+fx.eventID+"/role-applications", http.StatusOK).Body), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || !listed[0].AccountLinked || listed[0].Access == nil || *listed[0].Access != "member" {
		t.Fatalf("applications = %#v", listed)
	}
}

// Accepting without inviting says so to nobody else, and a later invitation gets its own email.
func TestInviteAnApplicantLater(t *testing.T) {
	fx := newClaimFixture(t)
	email := fx.email("later")
	applied := postJSON(t, fx.app, nil, "/api/public/events/"+fx.slug+"/role-applications", map[string]any{
		"roleId": fx.roleID, "applicantName": "Lee", "applicantEmail": email,
	}, http.StatusOK)
	reviewPath := "/api/events/" + fx.eventID + "/role-applications/" + mustString(t, applied.JSON, "id")
	if review := patchJSON(t, fx.app, fx.ownerCookie, reviewPath, map[string]any{"status": "accepted"}, http.StatusOK); mustString(t, review.JSON, "access") != "none" {
		t.Fatalf("review = %s", review.Body)
	}
	if sent := emailBodies(t, fx.app, email, "event_role_application"); len(sent) != 1 || strings.Contains(sent[0], "/invite/") {
		t.Fatalf("emails = %q", sent)
	}
	patchJSON(t, fx.app, fx.ownerCookie, reviewPath, map[string]any{"status": "accepted", "invite": true}, http.StatusOK)
	sent := emailBodies(t, fx.app, email, "workspace_invitation")
	if len(sent) != 1 {
		t.Fatalf("invitations sent = %q", sent)
	}
	mustContain(t, sent[0], "Join Signal Collective on Subcult OS\n", "Owner invited you to join Signal Collective on Subcult OS as a participant.", "\nhttp://public.test/invite/", email)
}

func TestInvitationsAreReplacedCancelledAndDeclined(t *testing.T) {
	fx := newLifecycleFixture(t)
	email := "invitee+" + fx.suffix + "@example.test"
	path := "/api/workspaces/" + fx.workspaceID + "/invitations"
	invite := func(role string) (id, accept string) {
		t.Helper()
		created := postJSON(t, fx.app, fx.ownerCookie, path, map[string]any{"email": email, "role": role}, http.StatusOK)
		return mustString(t, created.JSON, "id"), "/api/invitations/" + mustString(t, created.JSON, "token") + "/accept"
	}
	cookie := signupAndVerifyCookie(t, fx.app, email, "Invitee")
	stranger := signupAndVerifyCookie(t, fx.app, "stranger+"+fx.suffix+"@example.test", "Stranger")

	// The newest invitation decides the access, so the older link ends.
	_, asCrew := invite("crew")
	id, asParticipant := invite("participant")
	postJSON(t, fx.app, cookie, asCrew, nil, http.StatusNotFound)
	if open := pendingInvitations(t, fx.app, cookie); len(open) != 1 || open[0].ID != id {
		t.Fatalf("open invitations = %#v", open)
	}

	// Nobody else can use, decline or cancel it.
	postJSON(t, fx.app, stranger, asParticipant, nil, http.StatusForbidden)
	postJSON(t, fx.app, stranger, "/api/me/invitations/"+id+"/accept", nil, http.StatusForbidden)
	doJSON(t, http.MethodDelete, fx.app, stranger, "/api/me/invitations/"+id, nil, http.StatusNotFound)
	doJSON(t, http.MethodDelete, fx.app, stranger, path+"/"+id, nil, http.StatusForbidden)
	doJSON(t, http.MethodDelete, fx.app, fx.memberCookie, path+"/"+id, nil, http.StatusForbidden)
	postJSON(t, fx.app, nil, "/api/me/invitations/"+id+"/accept", nil, http.StatusUnauthorized)
	if len(pendingInvitations(t, fx.app, stranger)) != 0 {
		t.Fatal("a stranger sees the invitation")
	}

	doJSON(t, http.MethodDelete, fx.app, cookie, "/api/me/invitations/"+id, nil, http.StatusNoContent)
	postJSON(t, fx.app, cookie, asParticipant, nil, http.StatusNotFound)
	id, asParticipant = invite("participant")
	doJSON(t, http.MethodDelete, fx.app, fx.ownerCookie, path+"/"+id, nil, http.StatusNoContent)
	postJSON(t, fx.app, cookie, asParticipant, nil, http.StatusNotFound)
	if len(pendingInvitations(t, fx.app, cookie)) != 0 {
		t.Fatal("a cancelled invitation is still open")
	}

	// A used invitation cannot be cancelled, and a member cannot be invited.
	id, asParticipant = invite("participant")
	postJSON(t, fx.app, cookie, asParticipant, nil, http.StatusOK)
	doJSON(t, http.MethodDelete, fx.app, fx.ownerCookie, path+"/"+id, nil, http.StatusNotFound)
	postJSON(t, fx.app, fx.ownerCookie, path, map[string]any{"email": email, "role": "crew"}, http.StatusConflict)
}

// Someone who comes back gets the access of the new invitation and nothing of the old.
func TestReturningMemberGetsTheInvitedAccess(t *testing.T) {
	fx := newLifecycleFixture(t)
	email := "member+" + fx.suffix + "@example.test"
	var memberID string
	if err := fx.app.db.QueryRow(t.Context(), `
		select m.id from workspace_members m join people p on p.id = m.person_id where m.workspace_id = $1 and p.email = $2
	`, fx.workspaceID, email).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	memberPath := "/api/workspaces/" + fx.workspaceID + "/members/" + memberID
	patchJSON(t, fx.app, fx.ownerCookie, memberPath, map[string]any{"role": "organizer", "expiresAt": time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)}, http.StatusOK)

	// Expired access is restored on the member list, not by an invitation.
	invite := map[string]any{"email": email, "role": "participant"}
	path := "/api/workspaces/" + fx.workspaceID + "/invitations"
	postJSON(t, fx.app, fx.ownerCookie, path, invite, http.StatusConflict)

	doJSON(t, http.MethodDelete, fx.app, fx.ownerCookie, memberPath, nil, http.StatusOK)
	created := postJSON(t, fx.app, fx.ownerCookie, path, invite, http.StatusOK)
	joined := postJSON(t, fx.app, fx.memberCookie, "/api/invitations/"+mustString(t, created.JSON, "token")+"/accept", nil, http.StatusOK)
	if mustString(t, joined.JSON, "role") != roleParticipant {
		t.Fatalf("joined = %s", joined.Body)
	}
	if role := mustString(t, getJSON(t, fx.app, fx.memberCookie, "/api/workspaces/"+fx.workspaceID, http.StatusOK).JSON, "role"); role != roleParticipant {
		t.Fatalf("role after coming back = %q", role)
	}
}

func TestInvitationLimit(t *testing.T) {
	fx := newLifecycleFixture(t)
	path := "/api/workspaces/" + fx.workspaceID + "/invitations"
	most := invitationLimit.most
	t.Cleanup(func() { invitationLimit.most = most })
	invitationLimit.most = 3
	for i := range 3 {
		postJSON(t, fx.app, fx.ownerCookie, path, map[string]any{"email": fmt.Sprintf("guest-%d@example.test", i)}, http.StatusOK)
	}
	postJSON(t, fx.app, fx.ownerCookie, path, map[string]any{"email": "guest-4@example.test"}, http.StatusTooManyRequests)
}

func TestEmailWords(t *testing.T) {
	if got := emailWords("  Night\r\n\tOwl  "); got != "Night Owl" {
		t.Fatalf("emailWords = %q", got)
	}
	if got := emailWords(strings.Repeat("é", 200)); got != strings.Repeat("é", 80)+"…" {
		t.Fatalf("emailWords = %q", got)
	}
}
