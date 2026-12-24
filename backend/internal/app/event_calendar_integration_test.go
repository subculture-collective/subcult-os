package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestGuestsPutAShowInTheirCalendar(t *testing.T) {
	r := newRefundFixture(t)
	start := time.Date(2026, 7, 1, 20, 0, 0, 0, time.UTC) // createEvent's start.
	r.app.now = func() time.Time { return start.AddDate(0, 0, -3) }
	calendar := func(address string, want int) map[string]string {
		t.Helper()
		rec := httptest.NewRecorder()
		r.app.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/public/events/"+address+"/calendar.ics", nil))
		if rec.Code != want {
			t.Fatalf("calendar of %s = %d %s", address, rec.Code, rec.Body)
		}
		if want != http.StatusOK {
			return nil
		}
		if kind, disposition := rec.Header().Get("Content-Type"), rec.Header().Get("Content-Disposition"); kind != "text/calendar; charset=utf-8" || disposition != `inline; filename="`+r.slug+`.ics"` {
			t.Fatalf("headers = %q, %q", kind, disposition)
		}
		if strings.Contains(rec.Body.String(), r.code) || strings.Contains(rec.Body.String(), "/tickets/") {
			t.Fatalf("the calendar file has a ticket: %s", rec.Body)
		}
		fields := map[string]string{}
		for line := range strings.SplitSeq(strings.ReplaceAll(rec.Body.String(), "\r\n ", ""), "\r\n") {
			name, value, _ := strings.Cut(line, ":")
			fields[name] = value
		}
		return fields
	}
	// The ticket names the page only while guests can open it.
	page := func(want any) {
		t.Helper()
		if show := mustObject(t, mustObject(t, getJSON(t, r.app, nil, "/api/tickets/"+r.code, http.StatusOK).JSON)["show"]); show["publicUrl"] != want {
			t.Fatalf("page on the ticket = %v, want %v", show["publicUrl"], want)
		}
	}
	url := r.app.publicEventURL(r.slug)

	first := calendar(r.slug, http.StatusOK)
	for name, want := range map[string]string{
		"UID": "event-" + r.eventID + "@os.subcult.tv", "SUMMARY": "Night Market", "LOCATION": "Warehouse District",
		"DTSTART": "20260701T200000Z", "DESCRIPTION": `Free community event.\n\n` + url,
	} {
		if first[name] != want {
			t.Errorf("%s = %q, want %q", name, first[name], want)
		}
	}
	if _, ends := first["DTEND"]; ends {
		t.Error("a show without an end has one in the calendar")
	}
	page(url)

	// The file of a moved show is a later one for the same entry.
	if _, err := r.app.db.Exec(t.Context(), `update events set updated_at = updated_at - interval '1 minute' where id = $1`, r.eventID); err != nil {
		t.Fatal(err)
	}
	before := calendar(r.eventID, http.StatusOK)
	r.move(r.ownerCookie, start.AddDate(0, 0, 7), false, http.StatusOK)
	moved := calendar(r.eventID, http.StatusOK)
	if moved["UID"] != before["UID"] || moved["DTSTART"] != "20260708T200000Z" || moved["LAST-MODIFIED"] <= before["LAST-MODIFIED"] {
		t.Fatalf("before = %v, moved = %v", before, moved)
	}

	r.postpone(r.ownerCookie, http.StatusOK)
	calendar(r.slug, http.StatusConflict)
	page(url)
	r.cancel(r.ownerCookie, http.StatusOK)
	calendar(r.slug, http.StatusConflict)
	page(url)
	r.hide(r.slug, "Reported.")
	calendar(r.slug, http.StatusNotFound)
	page(nil)
	draft := mustString(t, createEvent(t, r.lifecycleFixture, "Not yet", 9), "id")
	calendar(draft, http.StatusNotFound)
}
