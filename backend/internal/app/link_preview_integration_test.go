package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestSharedLinkSaysWhichShowItIs(t *testing.T) {
	r := newRefundFixture(t)
	r.app.now = func() time.Time { return time.Date(2026, 6, 28, 20, 0, 0, 0, time.UTC) }
	preview := func(address string, want int) string {
		t.Helper()
		rec := httptest.NewRecorder()
		r.app.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/public/events/"+address+"/link-preview", nil))
		if rec.Code != want {
			t.Fatalf("preview of %s = %d %s", address, rec.Code, rec.Body)
		}
		if kind := rec.Header().Get("Content-Type"); want == http.StatusOK && kind != "text/html; charset=utf-8" {
			t.Fatalf("content type = %q", kind)
		}
		if got := rec.Header().Values("X-Content-Type-Options"); len(got) != 1 || got[0] != "nosniff" {
			t.Fatalf("X-Content-Type-Options = %q", got)
		}
		return rec.Body.String()
	}
	has := func(tags string, want ...string) {
		t.Helper()
		for _, tag := range want {
			if strings.Count(tags, tag) != 1 {
				t.Errorf("want %s once in\n%s", tag, tags)
			}
		}
	}
	about := func(text string) []string {
		return []string{`<meta name="description" content="` + text + `" />`, `<meta property="og:description" content="` + text + `" />`}
	}

	// The event has no time zone, so its preview has no time.
	url := r.app.publicEventURL(r.slug)
	tags := preview(r.slug, http.StatusOK)
	has(tags, `<title>Night Market | Subcult OS</title>`, `<meta property="og:title" content="Night Market" />`,
		`<link rel="canonical" href="`+url+`" />`, `<meta property="og:url" content="`+url+`" />`)
	has(tags, about("Warehouse District · Free community event.")...)
	if preview(r.eventID, http.StatusOK) != tags {
		t.Error("the address with the ID has another preview")
	}

	// Everything about the site itself is as in the page that other addresses get.
	page, err := os.ReadFile("../../../web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	general := regexp.MustCompile(`<meta (property="og:(type|site_name|image[a-z:]*)"|name="twitter:[a-z:]+") .*>`).FindAllString(string(page), -1)
	if len(general) != 7 {
		t.Fatalf("tags in index.html = %q", general)
	}
	for _, tag := range general {
		has(tags, strings.ReplaceAll(tag, "%PUBLIC_WEB_URL%", strings.TrimRight(r.app.config.PublicWebURL, "/")))
	}

	odd := mustString(t, createEvent(t, r.lifecycleFixture, `Noise & "Friends" </title><!--# include virtual="/api/" -->`, 9), "id")
	patchJSON(t, r.app, r.ownerCookie, "/api/events/"+odd, map[string]any{
		"timeZone": "America/Chicago", "publicDescription": "Two rooms.\n\n" + strings.Repeat("Loud and louder. ", 40),
	}, http.StatusOK)
	preview(odd, http.StatusNotFound) // Still a draft.
	publishEvent(t, r.lifecycleFixture, odd)
	if _, err := r.app.db.Exec(t.Context(), `update events set image_url = 'https://pictures.example.test/a.jpg?b=1&c=2' where id = $1`, odd); err != nil {
		t.Fatal(err)
	}
	tags = preview(odd, http.StatusOK)
	has(tags, `<meta property="og:image" content="https://pictures.example.test/a.jpg?b=1&amp;c=2" />`, `</title>`,
		`<meta property="og:title" content="Noise &amp; &#34;Friends&#34; &lt;/title&gt;`)
	if strings.Contains(tags, "<!--") || strings.Contains(tags, "og-image.png") || strings.Contains(tags, "og:image:") {
		t.Errorf("tags = %s", tags)
	}
	description := regexp.MustCompile(`og:description" content="(.*)"`).FindStringSubmatch(tags)[1]
	if !strings.HasPrefix(description, "Wednesday 1 July 2026 at 15:00 CDT · Warehouse District · Two rooms. Loud and louder.") ||
		!strings.HasSuffix(description, "…") || len([]rune(description)) > 300 {
		t.Errorf("description = %q", description)
	}

	r.postpone(r.ownerCookie, http.StatusOK)
	tags = preview(r.slug, http.StatusOK)
	has(tags, `<title>Postponed: Night Market | Subcult OS</title>`)
	has(tags, about("No new date yet · Warehouse District · Free community event.")...)
	r.cancel(r.ownerCookie, http.StatusOK)
	tags = preview(r.slug, http.StatusOK)
	has(tags, `<title>Cancelled: Night Market | Subcult OS</title>`)

	r.hide(r.slug, "Reported.")
	preview(r.slug, http.StatusNotFound)
	preview("-", http.StatusNotFound)
	r.app.now = time.Now
	has(preview(odd, http.StatusOK), `<meta property="og:title" content="Past show: Noise`)
}
