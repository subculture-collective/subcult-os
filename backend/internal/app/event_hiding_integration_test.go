package app

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

func (r refundFixture) hide(address, reason string) EventVisibility {
	r.t.Helper()
	result, err := RunEventHide(r.t.Context(), r.app.db, address, reason)
	if err != nil {
		r.t.Fatal(err)
	}
	return result
}

func TestHiddenPageIsGoneForGuestsAndTheirTicketsStay(t *testing.T) {
	r := newRefundFixture(t)
	r.app.config.ReportEmail = "report@example.test"
	event := "/api/events/" + r.eventID
	patchJSON(t, r.app, r.ownerCookie, event, map[string]any{"ticketAllocation": 5}, http.StatusOK)
	roleID := mustString(t, postJSON(t, r.app, r.ownerCookie, event+"/roles", map[string]any{"name": "Performer", "description": "Play a set.", "capacity": 1, "public": true}, http.StatusOK).JSON, "id")
	listed := func() bool {
		t.Helper()
		return strings.Contains(string(getJSON(t, r.app, nil, "/api/public/events", http.StatusOK).Body), r.slug)
	}
	seen := func() any {
		t.Helper()
		shown := mustObject(t, getJSON(t, r.app, r.ownerCookie, event, http.StatusOK).JSON)
		if (shown["publicUrl"] == nil) != (shown["hiddenReason"] != nil) {
			t.Fatalf("the workspace gets the address of a hidden page: %v", shown)
		}
		return shown["hiddenReason"]
	}
	// guests expects one status from everything that a guest does at the page's own addresses.
	// The ticket that was already sold always opens.
	guests := func(when string, page int) {
		t.Helper()
		t.Log(when)
		for _, address := range []string{r.slug, r.eventID} {
			public := "/api/public/events/" + address
			getJSON(t, r.app, nil, public, page)
			getJSON(t, r.app, nil, public+"/roles", page)
			if page == http.StatusNotFound {
				postJSON(t, r.app, nil, public+"/paid-reservations", map[string]any{"email": r.email("late"), "displayName": "Late"}, page)
				postJSON(t, r.app, nil, public+"/role-applications", map[string]any{"roleId": roleID, "applicantName": "Alex", "applicantEmail": r.email("alex")}, page)
				postJSON(t, r.app, nil, public+"/ticket-emails", map[string]any{"email": r.email("buyer")}, page)
			}
		}
		if listed() != (page == http.StatusOK) {
			t.Fatalf("listed in Discover = %v", listed())
		}
		getJSON(t, r.app, nil, "/api/tickets/"+r.code, http.StatusOK)
	}

	guests("before", http.StatusOK)
	if page := mustObject(t, getJSON(t, r.app, nil, "/api/public/events/"+r.slug, http.StatusOK).JSON); page["reportEmail"] != "report@example.test" || seen() != nil {
		t.Fatalf("public page = %v", page)
	}

	hidden := r.hide("http://public.test/e/"+r.slug+"/?ref=mail", "  Reported as a copy of another show. ")
	if !hidden.Changed || hidden.ID != r.eventID || hidden.Status != "published" || *hidden.HiddenReason != "Reported as a copy of another show." {
		t.Fatalf("hidden = %+v", hidden)
	}
	guests("hidden", http.StatusNotFound)
	if r.hide(r.eventID, "Reported as a copy of another show.").Changed || !r.hide(r.eventID, "It copies another show.").Changed {
		t.Fatal("only another reason changes a hidden page")
	}

	// The workspace reads the reason, and nothing it does brings the page back.
	patchJSON(t, r.app, r.ownerCookie, event, map[string]any{"publicDescription": "Our own words."}, http.StatusOK)
	if seen() != "It copies another show." {
		t.Fatalf("the workspace reads %v", seen())
	}
	guests("edited", http.StatusNotFound)
	postJSON(t, r.app, r.memberCookie, event+"/door/check-ins", map[string]any{"code": r.code}, http.StatusOK)

	if shown := r.hide(r.slug, ""); !shown.Changed || shown.HiddenReason != nil || r.hide(r.slug, "").Changed {
		t.Fatalf("shown = %+v", shown)
	}
	guests("shown again", http.StatusOK)

	var entries []string
	if err := r.app.db.QueryRow(t.Context(), `
		select array_agg(action || ':' || coalesce(metadata->>'reason', '') || ':' || (actor_person_id is null) order by created_at)
		from audit_entries where subject_id = $1 and action in ('event.hidden', 'event.shown')
	`, r.eventID).Scan(&entries); err != nil {
		t.Fatal(err)
	}
	if want := []string{"event.hidden:Reported as a copy of another show.:true", "event.hidden:It copies another show.:true", "event.shown::true"}; !slices.Equal(entries, want) {
		t.Fatalf("audit entries = %q", entries)
	}
}

func TestHiddenDraftCanBePublishedAndStaysHidden(t *testing.T) {
	fx := newLifecycleFixture(t)
	eventID := mustString(t, createEvent(t, fx, "Night Market", 1), "id")
	if _, err := RunEventHide(t.Context(), fx.app.db, eventID, "Reported before."); err != nil {
		t.Fatal(err)
	}
	slug := mustString(t, publishEvent(t, fx, eventID), "publicSlug")
	getJSON(t, fx.app, nil, "/api/public/events/"+slug, http.StatusNotFound)
	postJSON(t, fx.app, nil, "/api/public/events/"+slug+"/reservations", map[string]any{"email": fx.email("guest")}, http.StatusNotFound)
}

func TestEventHideRefusesWhatItCannotDo(t *testing.T) {
	fx := newLifecycleFixture(t)
	eventID := mustString(t, createEvent(t, fx, "Night Market", 1), "id")
	for _, tc := range []struct{ address, reason, want string }{
		{"https://public.test/e/another-show", "x", "no event has the address"},
		{"https://public.test/", "x", "no event has the address"},
		{"https://public.test/%zz", "x", "address is not valid"},
		{eventID, strings.Repeat("é", 501), "500 characters or fewer"},
	} {
		if _, err := RunEventHide(t.Context(), fx.app.db, tc.address, tc.reason); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("RunEventHide(%q) = %v, want %q", tc.address, err, tc.want)
		}
	}
	if _, err := RunEventHide(t.Context(), fx.app.db, eventID, strings.Repeat("é", 500)); err != nil {
		t.Fatal(err)
	}
}
