package app

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stripe/stripe-go/v85"
)

func (r refundFixture) cancel(cookie *http.Cookie, want int) testResponse {
	r.t.Helper()
	return postJSON(r.t, r.app, cookie, "/api/events/"+r.eventID+"/cancel", map[string]any{}, want)
}

func TestCancellingAShowStopsSalesAndAdmission(t *testing.T) {
	r := newRefundFixture(t)
	public := "/api/public/events/" + r.slug
	listed := func() bool {
		return strings.Contains(getJSON(t, r.app, nil, "/api/public/events", http.StatusOK).Body, r.eventID)
	}
	// Room for one more ticket, so only the cancellation can stop a sale.
	patchJSON(t, r.app, r.ownerCookie, "/api/events/"+r.eventID, map[string]any{"ticketAllocation": 2}, http.StatusOK)
	if !listed() || r.remaining() != 1 {
		t.Fatalf("before: listed=%v remaining=%d", listed(), r.remaining())
	}
	memberID, _ := memberIdentity(t, r.lifecycleFixture)
	if _, err := r.app.db.Exec(t.Context(), `
		insert into event_staffing_items (event_id, title, kind, starts_at, assigned_person_id, status, created_by_person_id)
		values ($1, 'Doors', 'shift', now() + interval '1 day', $2, 'assigned', $2)
	`, r.eventID, memberID); err != nil {
		t.Fatal(err)
	}

	r.cancel(nil, http.StatusUnauthorized)
	r.cancel(r.memberCookie, http.StatusForbidden)
	cancelled := mustObject(t, r.cancel(r.ownerCookie, http.StatusOK).JSON)
	if cancelled["status"] != "cancelled" || cancelled["cancelledAt"] == nil {
		t.Fatalf("cancelled event = %v", cancelled)
	}
	if again := mustObject(t, r.cancel(r.ownerCookie, http.StatusOK).JSON); again["cancelledAt"] != cancelled["cancelledAt"] {
		t.Fatalf("cancelling again moved the time: %v", again)
	}

	page := mustObject(t, getJSON(t, r.app, nil, public, http.StatusOK).JSON)
	if page["status"] != "cancelled" || r.remaining() != 0 || page["isFull"] != true || listed() {
		t.Fatalf("public page = %v, listed=%v", page, listed())
	}
	postJSON(t, r.app, nil, public+"/paid-reservations", map[string]any{"email": r.email("late")}, http.StatusNotFound)
	postJSON(t, r.app, nil, public+"/reservations", map[string]any{"email": r.email("late")}, http.StatusNotFound)
	getJSON(t, r.app, nil, public+"/roles", http.StatusNotFound)
	ticket := mustObject(t, getJSON(t, r.app, nil, "/api/tickets/"+r.code, http.StatusOK).JSON)
	if ticket["eventCancelled"] != true || ticket["paymentStatus"] != "paid" {
		t.Fatalf("ticket = %v", ticket)
	}
	if show := mustObject(t, ticket["show"]); show["title"] != page["title"] || show["startsAt"] != page["startsAt"] || show["locationDisplay"] != page["locationDisplay"] {
		t.Fatalf("ticket is for %v, page = %v", show, page)
	}
	if door := postJSON(t, r.app, r.memberCookie, "/api/events/"+r.eventID+"/door/check-ins", map[string]any{"code": r.code}, http.StatusConflict); !strings.Contains(door.Body, "cancelled") {
		t.Fatalf("door says %s", door.Body)
	}
	if portal := getJSON(t, r.app, r.memberCookie, "/api/me/participant-portal", http.StatusOK); !strings.Contains(portal.Body, "Night Market (cancelled)") {
		t.Fatalf("crew schedule = %s", portal.Body)
	}
	if publish := postJSON(t, r.app, r.ownerCookie, "/api/events/"+r.eventID+"/publish", map[string]any{}, http.StatusConflict); !strings.Contains(publish.Body, "event is cancelled") {
		t.Fatalf("publish says %s", publish.Body)
	}
	// The organizer can still tell guests why.
	patchJSON(t, r.app, r.ownerCookie, "/api/events/"+r.eventID, map[string]any{"publicDescription": "The band is ill."}, http.StatusOK)

	// Nothing was refunded until someone asks for it.
	r.expect("paid", "", 0)
	r.refund(r.ownerCookie, http.StatusOK)
	r.expect("refunded", "succeeded", 1)

	report := mustObject(t, postJSON(t, r.app, r.ownerCookie, "/api/events/"+r.eventID+"/end-of-night", map[string]any{}, http.StatusOK).JSON)
	if report["noShows"] != float64(0) {
		t.Fatalf("report = %v", report)
	}
	closed := mustObject(t, getJSON(t, r.app, r.ownerCookie, "/api/events/"+r.eventID, http.StatusOK).JSON)
	if closed["status"] != "end_of_night" || closed["cancelledAt"] != cancelled["cancelledAt"] {
		t.Fatalf("closed event = %v", closed)
	}
	r.cancel(r.ownerCookie, http.StatusConflict)

	var entries int
	if err := r.app.db.QueryRow(t.Context(), `select count(*) from audit_entries where action = 'event.cancelled' and subject_id = $1`, r.eventID).Scan(&entries); err != nil || entries != 1 {
		t.Fatalf("audit entries = %d, %v", entries, err)
	}
}

func TestOnlyAPublishedShowCanBeCancelled(t *testing.T) {
	fx := newLifecycleFixture(t)
	eventID := mustString(t, createEvent(t, fx, "Draft Show", 5), "id")
	postJSON(t, fx.app, fx.ownerCookie, "/api/events/"+eventID+"/cancel", map[string]any{}, http.StatusConflict)
	publishEvent(t, fx, eventID)
	postJSON(t, fx.app, nil, "/api/public/events/"+eventID+"/reservations", map[string]any{"email": fx.email("guest")}, http.StatusOK)
	postJSON(t, fx.app, fx.ownerCookie, "/api/events/"+eventID+"/end-of-night", map[string]any{}, http.StatusOK)
	postJSON(t, fx.app, fx.ownerCookie, "/api/events/"+eventID+"/cancel", map[string]any{}, http.StatusConflict)

	// A guest who missed a show that was on is still counted.
	report := mustObject(t, getJSON(t, fx.app, fx.ownerCookie, "/api/events/"+eventID+"/report", http.StatusOK).JSON)
	if report["noShows"] != float64(1) {
		t.Fatalf("report = %v", report)
	}
}

func TestCancellingAShowEndsOpenCheckouts(t *testing.T) {
	for _, paid := range []bool{false, true} {
		s := newSettlementFixture(t)
		s.buy(http.StatusOK)
		s.later(false)
		s.expect("pending", "ready")
		postJSON(t, s.app, s.ownerCookie, "/api/events/"+s.eventID+"/cancel", map[string]any{}, http.StatusOK)
		// Closing now would hide a payment that still arrives.
		postJSON(t, s.app, s.ownerCookie, "/api/events/"+s.eventID+"/end-of-night", map[string]any{}, http.StatusConflict)
		s.provider.paid = paid // The guest paid just before the checkout ended.
		s.later(false)
		if s.provider.ended != 1 {
			t.Fatalf("checkouts ended = %d", s.provider.ended)
		}
		if !paid {
			s.expect("cancelled", "expired")
			continue
		}
		s.expect("paid", "fulfilled")
		if tickets := getJSON(t, s.app, s.ownerCookie, "/api/events/"+s.eventID+"/paid-tickets", http.StatusOK).JSON.([]any); len(tickets) != 1 {
			t.Fatalf("paid tickets = %v", tickets)
		}
		var body string
		if err := s.app.db.QueryRow(t.Context(), `select body from email_outbox where related_type = 'ticket' and recipient_email = $1`, s.email("guest")).Scan(&body); err != nil || !strings.Contains(body, "Holds was cancelled while you were paying.") {
			t.Fatalf("email = %q, %v", body, err)
		}
	}
}

// Guests were told by nobody but these pages, so closing must not take them back.
func TestAClosedCancelledShowStaysCancelled(t *testing.T) {
	r := newRefundFixture(t)
	event, public := "/api/events/"+r.eventID, "/api/public/events/"+r.slug
	_, token := createDoorLink(t, r.lifecycleFixture, r.eventID, "Front door")
	role := mustString(t, postJSON(t, r.app, r.ownerCookie, event+"/roles", map[string]any{"name": "Crew", "description": "Any help welcome.", "capacity": 0, "public": true}, http.StatusOK).JSON, "id")
	apply := map[string]any{"roleId": role, "applicantName": "Alex", "applicantEmail": r.email("alex")}
	application := mustString(t, postJSON(t, r.app, nil, public+"/role-applications", apply, http.StatusOK).JSON, "id")

	r.cancel(r.ownerCookie, http.StatusOK)
	for _, closed := range []bool{false, true} {
		if closed {
			postJSON(t, r.app, r.ownerCookie, event+"/end-of-night", map[string]any{}, http.StatusOK)
		}
		if page := mustObject(t, getJSON(t, r.app, nil, public, http.StatusOK).JSON); page["status"] != "cancelled" || page["isFull"] != true {
			t.Fatalf("closed=%v: public page = %v", closed, page)
		}
		if door := postJSON(t, r.app, r.memberCookie, event+"/door/check-ins", map[string]any{"code": r.code}, http.StatusConflict); !strings.Contains(door.Body, "cancelled") {
			t.Fatalf("closed=%v: door says %s", closed, door.Body)
		}
		if found := getJSON(t, r.app, r.memberCookie, event+"/door/tickets?query=refund", http.StatusOK).JSON.([]any); len(found) != 1 || mustObject(t, found[0])["admissionEligible"] != false {
			t.Fatalf("closed=%v: door list = %v", closed, found)
		}
		assertLinkStatus(t, r.app, r.eventID, token, "check-ins", map[string]any{"code": r.code}, http.StatusForbidden)
		postJSON(t, r.app, nil, public+"/role-applications", apply, http.StatusNotFound)
		if review := patchJSON(t, r.app, r.ownerCookie, event+"/role-applications/"+application, map[string]any{"status": "accepted"}, http.StatusConflict); !strings.Contains(review.Body, "cancelled") {
			t.Fatalf("closed=%v: review says %s", closed, review.Body)
		}
	}
	patchJSON(t, r.app, r.ownerCookie, event+"/role-applications/"+application, map[string]any{"status": "rejected"}, http.StatusOK)
	if summary := doJSON(t, http.MethodPut, r.app, r.ownerCookie, event+"/money-summary", map[string]any{}, http.StatusConflict); !strings.Contains(summary.Body, "cancelled") {
		t.Fatalf("money summary says %s", summary.Body)
	}
}

func TestGuestReadsWhatBecameOfTheRefund(t *testing.T) {
	for _, closed := range []bool{false, true} {
		r := newRefundFixture(t)
		guest := func(paymentStatus string, refundFailed bool) {
			t.Helper()
			if ticket := mustObject(t, getJSON(t, r.app, nil, "/api/tickets/"+r.code, http.StatusOK).JSON); ticket["paymentStatus"] != paymentStatus || ticket["refundFailed"] != refundFailed {
				t.Fatalf("closed=%v: ticket = %v, want %s, failed=%v", closed, ticket, paymentStatus, refundFailed)
			}
		}
		r.cancel(r.ownerCookie, http.StatusOK)
		if closed {
			postJSON(t, r.app, r.ownerCookie, "/api/events/"+r.eventID+"/end-of-night", map[string]any{}, http.StatusOK)
		}
		guest("paid", false)
		r.refund(r.ownerCookie, http.StatusOK)
		guest("refunded", false)

		// The card can still send the money back to Stripe.
		r.settle(refundFailed, refundCardUnavailable)
		r.send(r.notice(stripe.EventTypeRefundFailed, r.paymentID))
		if closed {
			guest("paid", false) // This ticket never changed, so it says again that nothing came back.
		} else {
			guest("refunded", true)
		}
	}
}

func TestGuestReadsARefundFromBeforeRefundsWereKept(t *testing.T) {
	r := newRefundFixture(t)
	if _, err := r.app.db.Exec(t.Context(), `update tickets set payment_status = 'refunded' where id = $1`, r.ticketID); err != nil {
		t.Fatal(err)
	}
	if ticket := mustObject(t, getJSON(t, r.app, nil, "/api/tickets/"+r.code, http.StatusOK).JSON); ticket["paymentStatus"] != "refunded" || ticket["refundFailed"] != false {
		t.Fatalf("ticket = %v", ticket)
	}
}
