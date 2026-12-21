package app

import (
	"net/http"
	"testing"
)

// Every operator role works events. A participant does not, and neither does
// someone whose membership has ended.
func TestOperateRoutesAdmitEveryOperatorRole(t *testing.T) {
	fx := newLifecycleFixture(t)
	personID, memberRowID := memberIdentity(t, fx)
	eventID := mustString(t, createEvent(t, fx, "Role Matrix Show", 100), "id")
	workspace, event := "/api/workspaces/"+fx.workspaceID, "/api/events/"+eventID
	reads := []string{workspace + "/events", workspace + "/commitments", event, event + "/commitments", event + "/roles", event + "/staffing"}

	setMembership := func(role string, revoked bool) {
		t.Helper()
		if _, err := fx.app.db.Exec(t.Context(), `
			update workspace_members set role = $3, revoked_at = case when $4 then now() end where id = $1 and person_id = $2
		`, memberRowID, personID, role, revoked); err != nil {
			t.Fatal(err)
		}
	}
	check := func(name, method, path string, body any, want int) {
		t.Helper()
		if code, reply := rawJSON(fx.app, fx.memberCookie, method, path, body); code != want {
			t.Errorf("%s: %s %s = %d %s, want %d", name, method, path, code, reply, want)
		}
	}

	for i, tc := range []struct {
		role                string
		revoked             bool
		read, rename, price int
	}{
		{role: roleOwner, read: http.StatusOK, rename: http.StatusOK, price: http.StatusOK},
		{role: roleOrganizer, read: http.StatusOK, rename: http.StatusOK, price: http.StatusForbidden},
		{role: roleFinance, read: http.StatusOK, rename: http.StatusForbidden, price: http.StatusOK},
		{role: roleDoor, read: http.StatusOK, rename: http.StatusForbidden, price: http.StatusForbidden},
		{role: roleCrew, read: http.StatusOK, rename: http.StatusForbidden, price: http.StatusForbidden},
		{role: roleMember, read: http.StatusOK, rename: http.StatusForbidden, price: http.StatusForbidden},
		{role: roleParticipant, read: http.StatusForbidden, rename: http.StatusForbidden, price: http.StatusForbidden},
		{role: roleOwner, revoked: true, read: http.StatusForbidden, rename: http.StatusForbidden, price: http.StatusForbidden},
	} {
		setMembership(tc.role, tc.revoked)
		name := tc.role
		if tc.revoked {
			name += " (revoked)"
		}
		for _, path := range reads {
			check(name, http.MethodGet, path, nil, tc.read)
		}
		check(name, http.MethodPatch, event, map[string]any{"title": "Renamed as " + name}, tc.rename)
		check(name, http.MethodPatch, event, map[string]any{"pricingMode": "fixed", "ticketPriceCents": 1500 + 100*i, "ticketCurrency": "usd"}, tc.price)
	}
}
