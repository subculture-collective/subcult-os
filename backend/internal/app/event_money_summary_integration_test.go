package app

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stripe/stripe-go/v85"
)

type moneySummaryFixture struct {
	lifecycleFixture
	eventID, slug, path, publicPath string
	lines                           int
}

// newMoneySummaryFixture closes a show with one paid ticket, one adjustment and
// one payment. Each private text on them starts with SENTINEL.
func newMoneySummaryFixture(t *testing.T) *moneySummaryFixture {
	t.Helper()
	fx := &moneySummaryFixture{lifecycleFixture: newLifecycleFixture(t)}
	fx.eventID = mustString(t, createEvent(t, fx.lifecycleFixture, "Basement Benefit", 8), "id")
	fx.slug = mustString(t, publishEvent(t, fx.lifecycleFixture, fx.eventID), "publicSlug")
	fx.path = "/api/events/" + fx.eventID + "/money-summary"
	fx.publicPath = "/api/public/events/" + fx.slug + "/money-summary"
	insertTicketWithPaymentStatus(t, fx.lifecycleFixture, fx.eventID, "sentinel-buyer@example.test", "SENTINEL buyer", "paid", 64000, "usd")
	insertTicketWithPaymentStatus(t, fx.lifecycleFixture, fx.eventID, fx.email("refunded"), "Refunded", "refunded", 1000, "usd")
	return fx
}

func (fx *moneySummaryFixture) post(t *testing.T, path string, body map[string]any) map[string]any {
	t.Helper()
	return mustObject(t, postJSON(t, fx.app, fx.ownerCookie, "/api/events/"+fx.eventID+path, body, http.StatusOK).JSON)
}

func (fx *moneySummaryFixture) pay(t *testing.T, amountCents int, corrects string) string {
	t.Helper()
	fx.lines++
	body := map[string]any{
		"entryType": "actual_payment", "direction": "expense", "amountCents": amountCents, "currency": "usd",
		"label": "SENTINEL payee", "reason": "SENTINEL private note", "occurredAt": "2026-07-02T03:00:00Z",
		"requestKey": fmt.Sprintf("20000000-0000-4000-8000-%012d", fx.lines),
	}
	if corrects != "" {
		body["correctsLineId"] = corrects
	}
	return mustString(t, fx.post(t, "/finance-lines", body), "id")
}

func (fx *moneySummaryFixture) draft(t *testing.T) map[string]any {
	t.Helper()
	return mustObject(t, getJSON(t, fx.app, fx.ownerCookie, fx.path, http.StatusOK).JSON)
}

func (fx *moneySummaryFixture) public(t *testing.T) testResponse {
	t.Helper()
	response := getJSON(t, fx.app, nil, fx.publicPath, http.StatusOK)
	if strings.Contains(strings.ToLower(response.Body), "sentinel") {
		t.Fatalf("public summary leaked private text: %s", response.Body)
	}
	return response
}

func TestMoneySummaryJourney(t *testing.T) {
	fx := newMoneySummaryFixture(t)
	getJSON(t, fx.app, fx.ownerCookie, fx.path, http.StatusConflict)
	patchJSON(t, fx.app, fx.ownerCookie, "/api/events/"+fx.eventID, map[string]any{"timeZone": "America/Chicago"}, http.StatusOK)
	fx.post(t, "/end-of-night", map[string]any{})
	fx.post(t, "/settlement/adjustments", map[string]any{"amountCents": -1000, "label": "SENTINEL adjustment", "reason": "SENTINEL reason"})
	paymentID := fx.pay(t, 48000, "")

	// Nothing can be read, previewed or published until the settlement is final.
	request := map[string]any{"revision": strings.Repeat("0", 64), "categories": map[string]string{}, "remainder": "next_show"}
	getJSON(t, fx.app, fx.ownerCookie, fx.path, http.StatusConflict)
	postJSON(t, fx.app, fx.ownerCookie, fx.path+"/preview", request, http.StatusConflict)
	doJSON(t, http.MethodPut, fx.app, fx.ownerCookie, fx.path, request, http.StatusConflict)
	fx.post(t, "/settlement/finalize", map[string]any{})

	draft := fx.draft(t)
	if draft["published"] != nil || draft["remainder"] != "unspecified" || len(draft["entries"].([]any)) != 3 {
		t.Fatalf("first draft = %#v", draft)
	}
	getJSON(t, fx.app, nil, fx.publicPath, http.StatusNotFound)

	request = map[string]any{"revision": draft["revision"], "remainder": "next_show", "categories": map[string]string{"payment:" + paymentID: "performers"}}
	preview := postJSON(t, fx.app, fx.ownerCookie, fx.path+"/preview", request, http.StatusOK)
	getJSON(t, fx.app, nil, fx.publicPath, http.StatusNotFound)
	published := doJSON(t, http.MethodPut, fx.app, fx.ownerCookie, fx.path, request, http.StatusOK)
	show := mustObject(t, fx.public(t).JSON)
	summary := mustObject(t, show["moneySummary"])
	if fmt.Sprint(summary["currencies"]) != fmt.Sprint(mustObject(t, preview.JSON)["currencies"]) {
		t.Fatalf("published %v differs from preview %v", summary, preview.JSON)
	}
	want := "[map[currency:usd in:[map[amountCents:64000 category:tickets]] inCents:64000 out:[map[amountCents:48000 category:performers] map[amountCents:1000 category:other_costs]] outCents:49000 remainderCents:15000]]"
	if fmt.Sprint(summary["currencies"]) != want || summary["outOfDate"] != false || summary["remainder"] != "next_show" {
		t.Fatalf("public summary = %v", summary)
	}
	if show["title"] != "Basement Benefit" || show["publicSlug"] != fx.slug || show["timeZone"] != "America/Chicago" || len(show) != 5 || len(summary) != 4 {
		t.Fatalf("public show = %v", show)
	}
	// The ID address works too, and the event itself stays closed to the public.
	getJSON(t, fx.app, nil, "/api/public/events/"+fx.eventID+"/money-summary", http.StatusOK)
	getJSON(t, fx.app, nil, "/api/public/events/"+fx.slug, http.StatusNotFound)

	// A corrected payment marks the public summary out of date and keeps its totals.
	correctionID := fx.pay(t, 50000, paymentID)
	stale := mustObject(t, mustObject(t, fx.public(t).JSON)["moneySummary"])
	if stale["outOfDate"] != true || fmt.Sprint(stale["currencies"]) != want {
		t.Fatalf("stale summary = %v", stale)
	}
	doJSON(t, http.MethodPut, fx.app, fx.ownerCookie, fx.path, request, http.StatusConflict)
	draft = fx.draft(t)
	if mustObject(t, draft["published"])["outOfDate"] != true || draft["remainder"] != "next_show" {
		t.Fatalf("stale draft = %#v", draft)
	}
	categories := map[string]string{}
	for _, entry := range draft["entries"].([]any) {
		categories[mustString(t, entry, "key")] = mustString(t, entry, "category")
	}
	if categories["payment:"+paymentID] != "performers" || categories["payment:"+correctionID] != "" {
		t.Fatalf("a corrected payment lost its category: %v", categories)
	}
	request["revision"], request["categories"] = draft["revision"], categories
	doJSON(t, http.MethodPut, fx.app, fx.ownerCookie, fx.path, request, http.StatusOK)
	fresh := mustObject(t, mustObject(t, fx.public(t).JSON)["moneySummary"])
	if fresh["outOfDate"] != false || !strings.Contains(fmt.Sprint(fresh["currencies"]), "outCents:51000 remainderCents:13000") {
		t.Fatalf("republished summary = %v", fresh)
	}
	if published.JSON == nil {
		t.Fatal("publishing returned no draft")
	}

	doJSON(t, http.MethodDelete, fx.app, fx.ownerCookie, fx.path, nil, http.StatusOK)
	doJSON(t, http.MethodDelete, fx.app, fx.ownerCookie, fx.path, nil, http.StatusOK)
	getJSON(t, fx.app, nil, fx.publicPath, http.StatusNotFound)
	var actions string
	if err := fx.app.db.QueryRow(t.Context(), `select string_agg(action, ',' order by created_at) from audit_entries where subject_id = $1 and action like 'event.money_summary%'`, fx.eventID).Scan(&actions); err != nil {
		t.Fatal(err)
	}
	if actions != "event.money_summary_published,event.money_summary_published,event.money_summary_withdrawn" {
		t.Fatalf("audit = %s", actions)
	}
}

func TestMoneySummaryAuthority(t *testing.T) {
	fx := newMoneySummaryFixture(t)
	fx.post(t, "/end-of-night", map[string]any{})
	fx.post(t, "/settlement/finalize", map[string]any{})
	_, memberID := memberIdentity(t, fx.lifecycleFixture)
	request := map[string]any{"revision": fx.draft(t)["revision"], "categories": map[string]string{}, "remainder": "organizers"}
	as := func(status int) {
		t.Helper()
		getJSON(t, fx.app, fx.memberCookie, fx.path, status)
		postJSON(t, fx.app, fx.memberCookie, fx.path+"/preview", request, status)
		doJSON(t, http.MethodPut, fx.app, fx.memberCookie, fx.path, request, status)
		doJSON(t, http.MethodDelete, fx.app, fx.memberCookie, fx.path, nil, status)
	}
	setRole := func(role string) {
		t.Helper()
		if _, err := fx.app.db.Exec(t.Context(), `update workspace_members set role = $2 where id = $1`, memberID, role); err != nil {
			t.Fatal(err)
		}
	}
	for _, role := range []string{roleOrganizer, roleDoor, roleCrew, roleParticipant} {
		setRole(role)
		as(http.StatusForbidden)
	}
	setRole(roleFinance)
	as(http.StatusOK)
	postJSON(t, fx.app, fx.ownerCookie, "/api/workspaces/"+fx.workspaceID+"/members/"+memberID+"/revoke", map[string]any{}, http.StatusOK)
	as(http.StatusForbidden)
	doJSON(t, http.MethodPut, fx.app, nil, fx.path, request, http.StatusUnauthorized)
}

func TestMoneySummaryLeavesOutMoneyThatGuestsGotBack(t *testing.T) {
	r := newRefundFixture(t)
	event := "/api/events/" + r.eventID
	r.inStripe(500)
	r.send(r.notice(stripe.EventTypeChargeRefunded, r.paymentID))
	postJSON(t, r.app, r.ownerCookie, event+"/end-of-night", map[string]any{}, http.StatusOK)
	postJSON(t, r.app, r.ownerCookie, event+"/settlement/finalize", map[string]any{}, http.StatusOK)
	draft := func() map[string]any {
		return mustObject(t, getJSON(t, r.app, r.ownerCookie, event+"/money-summary", http.StatusOK).JSON)
	}
	public := func() map[string]any {
		show := getJSON(t, r.app, nil, "/api/public/events/"+r.slug+"/money-summary", http.StatusOK)
		return mustObject(t, mustObject(t, show.JSON)["moneySummary"])
	}
	first := draft()
	if entry := mustObject(t, first["entries"].([]any)[0]); entry["amountCents"] != float64(1000) || entry["label"] != "Paid tickets, less refunds" {
		t.Fatalf("tickets = %v", entry)
	}
	request := map[string]any{"revision": first["revision"], "categories": map[string]string{}, "remainder": "next_show"}
	doJSON(t, http.MethodPut, r.app, r.ownerCookie, event+"/money-summary", request, http.StatusOK)
	if summary := public(); summary["outOfDate"] != false {
		t.Fatalf("public summary = %v", summary)
	}

	// The rest goes back after closing, which leaves the ticket and the report alone.
	r.inStripe(1000)
	r.send(r.notice(stripe.EventTypeChargeRefunded, r.paymentID))
	if summary := public(); summary["outOfDate"] != true {
		t.Fatalf("public summary = %v", summary)
	}
	if entries := draft()["entries"].([]any); len(entries) != 0 {
		t.Fatalf("no ticket money is left, but the draft has %v", entries)
	}
}
