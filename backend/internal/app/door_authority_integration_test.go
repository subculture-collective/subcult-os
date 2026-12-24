package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestDoorPermissionAndAdmissionDTO(t *testing.T) {
	fx := newLifecycleFixture(t)
	eventID := mustString(t, createEventWithPricing(t, fx, "Door Authority", 3, "fixed", 1500, "usd"), "id")
	publishEvent(t, fx, eventID)
	ticketID := insertTicketWithPaymentStatus(t, fx, eventID, "door-private@example.test", "Door Guest", "paid", 1500, "usd")
	code := ticketCode(t, fx, ticketID)
	_, memberID := memberIdentity(t, fx)
	if _, err := fx.app.db.Exec(t.Context(), `
		insert into contacts (workspace_id, display_name, email, notes, created_by_person_id)
		values ($1, 'Door private contact', 'door-contact-private@example.test', 'door-contact-private-note', $2)
	`, fx.workspaceID, ownerPersonID(t, fx)); err != nil {
		t.Fatal(err)
	}
	searchPath := "/api/events/" + eventID + "/door/tickets?query=door-private"
	checkInPath := "/api/events/" + eventID + "/door/check-ins"

	getJSON(t, fx.app, fx.ownerCookie, searchPath, http.StatusOK)
	getJSON(t, fx.app, fx.memberCookie, searchPath, http.StatusForbidden)
	postJSON(t, fx.app, fx.memberCookie, checkInPath, map[string]any{"code": code}, http.StatusForbidden)

	if _, err := fx.app.db.Exec(t.Context(), `update workspace_members set role = 'door' where id = $1`, memberID); err != nil {
		t.Fatal(err)
	}
	search := getJSON(t, fx.app, fx.memberCookie, searchPath, http.StatusOK)
	if got := search.Header.Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("door search cache-control = %q", got)
	}
	items := search.JSON.([]any)
	if len(items) != 1 {
		t.Fatalf("door search = %#v", search.JSON)
	}
	entry := mustObject(t, items[0])
	if entry["code"] != code || entry["displayName"] != "Door Guest" || entry["admissionEligible"] != true || entry["status"] != "reserved" {
		t.Fatalf("door ticket = %#v", entry)
	}
	for _, forbidden := range []string{"email", "amountCents", "currency", "paymentStatus", "eventId", "ticketUrl"} {
		if _, exists := entry[forbidden]; exists {
			t.Fatalf("door ticket exposed %s: %#v", forbidden, entry)
		}
	}
	if strings.Contains(search.Body, "door-private@example.test") || strings.Contains(search.Body, "door-contact-private@example.test") || strings.Contains(search.Body, "door-contact-private-note") {
		t.Fatalf("door search leaked a private value: %s", search.Body)
	}
	checkedIn := postJSON(t, fx.app, fx.memberCookie, checkInPath, map[string]any{"code": code}, http.StatusOK)
	if got := checkedIn.Header.Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("door check-in cache-control = %q", got)
	}
	checkedInTicket := mustObject(t, checkedIn.JSON)
	if checkedInTicket["status"] != "checked_in" || checkedInTicket["checkedInAt"] == "" || checkedInTicket["admissionEligible"] != true {
		t.Fatalf("check-in = %#v", checkedIn.JSON)
	}
	if _, exists := checkedInTicket["email"]; exists {
		t.Fatalf("check-in exposed email: %#v", checkedInTicket)
	}

	for _, role := range []string{roleMember, roleOrganizer, roleFinance, roleCrew} {
		if _, err := fx.app.db.Exec(t.Context(), `update workspace_members set role = $2, revoked_at = null, expires_at = null where id = $1`, memberID, role); err != nil {
			t.Fatal(err)
		}
		getJSON(t, fx.app, fx.memberCookie, searchPath, http.StatusForbidden)
		postJSON(t, fx.app, fx.memberCookie, checkInPath, map[string]any{"code": code}, http.StatusForbidden)
	}
	if _, err := fx.app.db.Exec(t.Context(), `update workspace_members set role = 'door', revoked_at = now() where id = $1`, memberID); err != nil {
		t.Fatal(err)
	}
	getJSON(t, fx.app, fx.memberCookie, searchPath, http.StatusForbidden)
	if _, err := fx.app.db.Exec(t.Context(), `update workspace_members set revoked_at = null, expires_at = now() - interval '1 second' where id = $1`, memberID); err != nil {
		t.Fatal(err)
	}
	postJSON(t, fx.app, fx.memberCookie, checkInPath, map[string]any{"code": code}, http.StatusForbidden)

	other := newLifecycleFixture(t, fx.app)
	getJSON(t, fx.app, other.ownerCookie, searchPath, http.StatusForbidden)

	if _, err := fx.app.db.Exec(t.Context(), `update workspace_members set role = 'door', expires_at = null where id = $1`, memberID); err != nil {
		t.Fatal(err)
	}
	otherEventID := mustString(t, createEvent(t, fx, "Other Door Event", 1), "id")
	postJSON(t, fx.app, fx.memberCookie, "/api/events/"+otherEventID+"/door/check-ins", map[string]any{"code": code}, http.StatusConflict)
}

func TestDoorCheckInRechecksActivePermissionAfterTicketLock(t *testing.T) {
	doorCheckInAfterTicketLock(t, func(t *testing.T, fx lifecycleFixture, memberID string) {
		if _, err := fx.app.db.Exec(t.Context(), `update workspace_members set revoked_at = now() where id = $1`, memberID); err != nil {
			t.Fatal(err)
		}
	})
}

// The post-lock check must use the time it runs, not the time the check-in's
// transaction started before it waited on the lock.
func TestDoorCheckInRechecksMembershipExpiryAfterTicketLock(t *testing.T) {
	doorCheckInAfterTicketLock(t, func(t *testing.T, fx lifecycleFixture, memberID string) {
		if _, err := fx.app.db.Exec(t.Context(), `update workspace_members set expires_at = clock_timestamp() + interval '500 milliseconds' where id = $1`, memberID); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
	})
}

// doorCheckInAfterTicketLock blocks a door staff check-in on the ticket row
// lock, runs change while it waits, and expects the check-in to be refused.
func doorCheckInAfterTicketLock(t *testing.T, change func(*testing.T, lifecycleFixture, string)) {
	t.Helper()
	fx := newLifecycleFixture(t)
	eventID := mustString(t, createEvent(t, fx, "Door Permission Race", 2), "id")
	publishEvent(t, fx, eventID)
	ticketID := insertTicketWithPaymentStatus(t, fx, eventID, "door-race@example.test", "Door Race", "free", 0, "usd")
	code := ticketCode(t, fx, ticketID)
	_, memberID := memberIdentity(t, fx)
	if _, err := fx.app.db.Exec(t.Context(), `update workspace_members set role = 'door' where id = $1`, memberID); err != nil {
		t.Fatal(err)
	}

	blocker, err := fx.app.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = blocker.Rollback(context.Background()) }()
	if _, err := blocker.Exec(t.Context(), `select id from tickets where code = $1 for update`, code); err != nil {
		t.Fatal(err)
	}

	result := make(chan int, 1)
	go func() {
		body, _ := json.Marshal(map[string]any{"code": code})
		req := httptest.NewRequest(http.MethodPost, "/api/events/"+eventID+"/door/check-ins", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(fx.memberCookie)
		rec := httptest.NewRecorder()
		fx.app.Handler().ServeHTTP(rec, req)
		result <- rec.Code
	}()

	deadline := time.Now().Add(10 * time.Second)
	blocked := false
	for time.Now().Before(deadline) {
		var waiting int
		if err := fx.app.db.QueryRow(t.Context(), `
			select count(*)
			from pg_stat_activity
			where datname = current_database()
			  and wait_event_type = 'Lock'
			  and query like '%from tickets%'
		`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting > 0 {
			blocked = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !blocked {
		t.Fatal("timed out waiting for door check-in to block on the ticket lock")
	}
	change(t, fx, memberID)
	if err := blocker.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}

	select {
	case status := <-result:
		if status != http.StatusForbidden {
			t.Fatalf("check-in after losing door access status=%d", status)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for blocked door check-in")
	}
	var status string
	if err := fx.app.db.QueryRow(t.Context(), `select status from tickets where code = $1`, code).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "reserved" {
		t.Fatalf("lost door access checked in ticket: %s", status)
	}
}

func TestDoorSaysWhyATicketDoesNotGiveEntry(t *testing.T) {
	fx := newLifecycleFixture(t)
	eventID := mustString(t, createEvent(t, fx, "Door Reasons", 10), "id")
	publishEvent(t, fx, eventID)
	_, token := createDoorLink(t, fx, eventID, "Front door")
	grantFixtureDoorPermission(t, fx)
	door := "/api/events/" + eventID + "/door/"
	search := func(link bool, query string) []any {
		t.Helper()
		if link {
			var found []any
			rec := assertLinkStatus(t, fx.app, eventID, token, "tickets?query="+url.QueryEscape(query), nil, http.StatusOK)
			if err := json.Unmarshal(rec.Body.Bytes(), &found); err != nil {
				t.Fatal(err)
			}
			return found
		}
		return getJSON(t, fx.app, fx.memberCookie, door+"tickets?query="+url.QueryEscape(query), http.StatusOK).JSON.([]any)
	}

	for status, words := range map[string]string{
		"free": "", "paid": "",
		"pending": "has not arrived", "cancelled": "cancelled or refunded", "refunded": "cancelled or refunded",
	} {
		name := "Guest " + status
		ticketID := insertTicketWithPaymentStatus(t, fx, eventID, status+"@example.test", name, status, 1500, "usd")
		code := ticketCode(t, fx, ticketID)
		for _, link := range []bool{false, true} {
			// A list of names holds only people the door can admit.
			if byName := search(link, name); (len(byName) == 1) != (words == "") {
				t.Fatalf("%s, link=%v: by name = %v", status, link, byName)
			}
			byCode := search(link, code)
			if len(byCode) != 1 {
				t.Fatalf("%s, link=%v: by code = %v", status, link, byCode)
			}
			ticket := mustObject(t, byCode[0])
			refusal, _ := ticket["refusal"].(string)
			if ticket["admissionEligible"] != (words == "") || (refusal == "") != (words == "") || !strings.Contains(refusal, words) {
				t.Fatalf("%s, link=%v: ticket = %v", status, link, ticket)
			}
			if link && ticket["code"] != "" {
				t.Fatalf("%s: a door link got the ticket code", status)
			}
			if words == "" {
				if link {
					continue // The signed-in door has let this guest in.
				}
				// A repeat is safe to send again, but it is not another admission.
				for _, already := range []bool{false, true} {
					in := mustObject(t, postJSON(t, fx.app, fx.memberCookie, door+"check-ins", map[string]any{"code": code}, http.StatusOK).JSON)
					if in["status"] != "checked_in" || in["alreadyCheckedIn"] != already {
						t.Fatalf("%s: check-in = %v, want already=%v", status, in, already)
					}
				}
				if used := mustObject(t, search(false, code)[0]); used["alreadyCheckedIn"] != true {
					t.Fatalf("%s: used ticket = %v", status, used)
				}
				continue
			}
			var refused string
			if link {
				refused = assertLinkStatus(t, fx.app, eventID, token, "check-ins", map[string]any{"code": code}, http.StatusConflict).Body.String()
			} else {
				refused = postJSON(t, fx.app, fx.memberCookie, door+"check-ins", map[string]any{"code": code}, http.StatusConflict).Body
			}
			if !strings.Contains(refused, refusal) {
				t.Fatalf("%s, link=%v: check-in says %s, search says %s", status, link, refused, refusal)
			}
		}
	}
}

func ticketCode(t *testing.T, fx lifecycleFixture, ticketID string) string {
	t.Helper()
	var code string
	if err := fx.app.db.QueryRow(t.Context(), `select code from tickets where id = $1`, ticketID).Scan(&code); err != nil {
		t.Fatal(err)
	}
	return code
}

// A handler that holds a transaction must not take a second pooled
// connection for its authority check; under load every request would hold
// one connection while waiting for another.
func TestTicketHandlersWithSingleConnection(t *testing.T) {
	fx := newLifecycleFixture(t)
	eventID := mustString(t, createEvent(t, fx, "Single Connection Door", 3), "id")
	publishEvent(t, fx, eventID)
	code := ticketCode(t, fx, insertTicketWithPaymentStatus(t, fx, eventID, "single-conn@example.test", "Single Conn", "free", 0, "usd"))

	config := fx.app.db.Config()
	config.MaxConns = 1
	config.MinConns = 0
	pool, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	single := New(fx.app.config, pool)

	send := func(method, path string, body map[string]any) int {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		raw, _ := json.Marshal(body)
		req := httptest.NewRequestWithContext(ctx, method, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(fx.ownerCookie)
		rec := httptest.NewRecorder()
		single.Handler().ServeHTTP(rec, req)
		return rec.Code
	}
	post := func(path string, body map[string]any) int { t.Helper(); return send(http.MethodPost, path, body) }
	if got := post("/api/events/"+eventID+"/door/check-ins", map[string]any{"code": code}); got != http.StatusOK {
		t.Fatalf("staff check-in on one connection = %d, want 200", got)
	}
	if got := post("/api/events/"+eventID+"/test-ticket", map[string]any{}); got != http.StatusOK {
		t.Fatalf("test ticket on one connection = %d, want 200", got)
	}
	if got := send(http.MethodPatch, "/api/events/"+eventID, map[string]any{"publicDescription": "Edited on one connection"}); got != http.StatusOK {
		t.Fatalf("event edit on one connection = %d, want 200", got)
	}
	if got := post("/api/events/"+eventID+"/door-links", map[string]any{"label": "One connection", "validFrom": time.Now().Add(-time.Minute), "validUntil": time.Now().Add(time.Hour)}); got != http.StatusCreated {
		t.Fatalf("door link on one connection = %d, want 201", got)
	}
}

// An event edit that waits for the row lock still sees a membership revoked
// during the wait, because the recheck runs after the lock on the same
// connection.
func TestEventEditRechecksMembershipOnItsOwnConnection(t *testing.T) {
	fx := newLifecycleFixture(t)
	eventID := mustString(t, createEvent(t, fx, "Edit Recheck", 3), "id")
	_, memberID := memberIdentity(t, fx)
	if _, err := fx.app.db.Exec(t.Context(), `update workspace_members set role='organizer' where id=$1`, memberID); err != nil {
		t.Fatal(err)
	}
	patchJSON(t, fx.app, fx.memberCookie, "/api/events/"+eventID, map[string]any{"title": "Organizer edit"}, http.StatusOK)

	blocker, err := fx.app.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = blocker.Rollback(t.Context()) }()
	if _, err := blocker.Exec(t.Context(), `select 1 from events where id=$1 for update`, eventID); err != nil {
		t.Fatal(err)
	}
	result := make(chan int, 1)
	go func() {
		req := httptest.NewRequest(http.MethodPatch, "/api/events/"+eventID, strings.NewReader(`{"title":"Late edit"}`))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(fx.memberCookie)
		rec := httptest.NewRecorder()
		fx.app.Handler().ServeHTTP(rec, req)
		result <- rec.Code
	}()
	deadline := time.Now().Add(10 * time.Second)
	for waiting := 0; waiting == 0; {
		if time.Now().After(deadline) {
			t.Fatal("event edit never blocked on the row lock")
		}
		if err := fx.app.db.QueryRow(t.Context(), `select count(*) from pg_stat_activity where datname=current_database() and wait_event_type='Lock'`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := fx.app.db.Exec(t.Context(), `update workspace_members set revoked_at=clock_timestamp() where id=$1`, memberID); err != nil {
		t.Fatal(err)
	}
	if err := blocker.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if status := <-result; status != http.StatusForbidden {
		t.Fatalf("edit after losing membership status=%d, want 403", status)
	}
}

// The report has counted who came, so nothing may change that afterwards.
func TestClosedShowTakesNoCheckInAndNoTicket(t *testing.T) {
	fx := newLifecycleFixture(t)
	eventID := mustString(t, createEvent(t, fx, "Free Show", 5), "id")
	slug := mustString(t, publishEvent(t, fx, eventID), "publicSlug")
	postJSON(t, fx.app, nil, "/api/public/events/"+slug+"/reservations", map[string]any{"email": fx.email("late")}, http.StatusOK)
	postJSON(t, fx.app, fx.ownerCookie, "/api/events/"+eventID+"/end-of-night", map[string]any{}, http.StatusOK)

	found := mustObject(t, getJSON(t, fx.app, fx.ownerCookie, "/api/events/"+eventID+"/door/tickets?query=late", http.StatusOK).JSON.([]any)[0])
	if found["admissionEligible"] != false || found["refusal"] != "This event is closed, so nobody else can be checked in." {
		t.Fatalf("door ticket = %v", found)
	}
	postJSON(t, fx.app, fx.ownerCookie, "/api/events/"+eventID+"/door/check-ins", map[string]any{"code": found["code"]}, http.StatusConflict)
	postJSON(t, fx.app, fx.ownerCookie, "/api/events/"+eventID+"/test-ticket", map[string]any{}, http.StatusConflict)
}
