package app

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	"github.com/stripe/stripe-go/v85"
)

func TestPaymentProblemCanBeMarkedAsHandledAndPutBack(t *testing.T) {
	r := newRefundFixture(t)
	otherEventID := mustString(t, createEventWithPricing(t, r.lifecycleFixture, "Other Night", 5, "fixed", 1500, "usd"), "id")
	dispute := r.notice(stripe.EventTypeChargeDisputeCreated, r.paymentID)
	r.send(dispute)
	r.send(r.notice(stripe.EventTypeChargeDisputeCreated, r.paymentID))
	path := func(eventID, problemID string) string {
		return "/api/events/" + eventID + "/payment-problems/" + problemID + "/handled"
	}
	mark := func(cookie *http.Cookie, handled bool) paymentProblemDTO {
		t.Helper()
		var problems []paymentProblemDTO
		reply := postJSON(t, r.app, cookie, path(r.eventID, dispute.ID), map[string]any{"handled": handled}, http.StatusOK)
		if err := json.Unmarshal([]byte(reply.Body), &problems); err != nil || len(problems) != 2 {
			t.Fatalf("problems = %s, %v", reply.Body, err)
		}
		if listed, _ := paymentProblems(t, r.lifecycleFixture, r.eventID); !reflect.DeepEqual(listed, problems) {
			t.Fatalf("the reply differs from the list: %+v and %+v", problems, listed)
		}
		if problems[0].ID != dispute.ID {
			problems[0], problems[1] = problems[1], problems[0]
		}
		if problems[1].HandledAt != nil {
			t.Fatalf("another problem was marked: %+v", problems[1])
		}
		return problems[0]
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := r.app.db.Exec(t.Context(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}

	_, memberID := memberIdentity(t, r.lifecycleFixture)
	for _, role := range []string{roleOrganizer, roleDoor, roleCrew} {
		exec(`update workspace_members set role = $2 where id = $1`, memberID, role)
		postJSON(t, r.app, r.memberCookie, path(r.eventID, dispute.ID), map[string]any{"handled": true}, http.StatusForbidden)
	}
	exec(`update workspace_members set role = 'finance' where id = $1`, memberID)
	exec(`update people set display_name = ' Rae ' where email = $1`, r.email("member"))

	first := mark(r.memberCookie, true)
	if first.HandledAt == nil || first.HandledBy == nil || *first.HandledBy != "Rae" {
		t.Fatalf("problem = %+v", first)
	}
	// Someone else who marks it too does not replace who did it.
	if again := mark(r.ownerCookie, true); !reflect.DeepEqual(again, first) {
		t.Fatalf("second mark = %+v, first %+v", again, first)
	}
	if back := mark(r.ownerCookie, false); back.HandledAt != nil || back.HandledBy != nil {
		t.Fatalf("problem put back = %+v", back)
	}
	mark(r.ownerCookie, false)
	if got := r.paymentStatus(); got != "paid" {
		t.Fatalf("ticket payment status = %s", got)
	}
	var handled, reopened int
	if err := r.app.db.QueryRow(t.Context(), `
		select count(*) filter (where action = 'event.payment_problem_handled'), count(*) filter (where action = 'event.payment_problem_reopened')
		from audit_entries where subject_id = $1 and metadata->>'stripeReference' = $2 and actor_person_id is not null
	`, r.eventID, dispute.ID).Scan(&handled, &reopened); err != nil || handled != 1 || reopened != 1 {
		t.Fatalf("audit entries: handled %d, reopened %d, %v", handled, reopened, err)
	}

	postJSON(t, r.app, r.ownerCookie, path(otherEventID, dispute.ID), map[string]any{"handled": true}, http.StatusNotFound)
	postJSON(t, r.app, r.ownerCookie, path(r.eventID, "evt_unknown"), map[string]any{"handled": true}, http.StatusNotFound)
	postJSON(t, r.app, r.ownerCookie, path(r.eventID, dispute.ID), map[string]any{}, http.StatusBadRequest)
}
