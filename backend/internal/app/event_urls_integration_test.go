package app

import (
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
)

func TestEventPublicSlug(t *testing.T) {
	fx := newLifecycleFixture(t)
	const id = "8e2bd54b-c17d-449d-b9f0-b1cba10efd29"
	for title, want := range map[string]string{
		"TEST – do not buy":                    "test-do-not-buy",
		"  Café Noël: Don’t Stop, It's 2027! ": "cafe-noel-dont-stop-its-2027",
		"夜市":                                   id,
		"!!!":                                  id,
		"11111111-2222-3333-4444-555555555555": id,
		strings.Repeat("abcdefghi ", 9):        strings.TrimSuffix(strings.Repeat("abcdefghi-", 6), "-"),
		strings.Repeat("a", 90):                strings.Repeat("a", 60),
	} {
		var slug string
		if err := fx.app.db.QueryRow(t.Context(), `select event_public_slug($1, $2)`, id, title).Scan(&slug); err != nil {
			t.Fatal(err)
		}
		if slug != want {
			t.Errorf("address of %q = %q, want %q", title, slug, want)
		}
	}
}

func TestPublicLinksWorkByAddressAndByID(t *testing.T) {
	fx := newLifecycleFixture(t)
	title := "Readable " + strings.ReplaceAll(fx.suffix, "_", " ")
	id := mustString(t, createEvent(t, fx, title, 9), "id")
	getJSON(t, fx.app, nil, "/api/public/events/"+id, http.StatusNotFound)
	published := publishEvent(t, fx, id)
	slug := mustString(t, published, "publicSlug")
	if !strings.HasPrefix(slug, "readable-") || !strings.HasSuffix(mustString(t, published, "publicUrl"), "/e/"+slug) {
		t.Fatalf("published event = %#v", published)
	}
	for i, link := range []string{slug, id, strings.ToUpper(id)} {
		event := mustObject(t, getJSON(t, fx.app, nil, "/api/public/events/"+link, http.StatusOK).JSON)
		if event["id"] != id || event["publicSlug"] != slug {
			t.Fatalf("event at %s = %#v", link, event)
		}
		getJSON(t, fx.app, nil, "/api/public/events/"+link+"/roles", http.StatusOK)
		postJSON(t, fx.app, nil, "/api/public/events/"+link+"/reservations", map[string]any{"email": string(rune('a'+i)) + "@example.test"}, http.StatusOK)
	}
}

func TestEventsWithOneTitleGetTheirOwnAddresses(t *testing.T) {
	fx := newLifecycleFixture(t)
	title := "Same night " + strings.ReplaceAll(fx.suffix, "_", " ")
	ids := make([]string, 4)
	for i := range ids {
		ids[i] = mustString(t, createEvent(t, fx, title, 1), "id")
	}
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Go(func() {
			if got := <-publishAsync(fx, id); got.status != http.StatusOK {
				t.Errorf("publish = %d %s", got.status, got.body)
			}
		})
	}
	wg.Wait()
	plain := 0
	for _, id := range ids {
		var slug string
		if err := fx.app.db.QueryRow(t.Context(), `select public_slug from events where id = $1`, id).Scan(&slug); err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(slug, "-"+id[:8]) {
			plain++
		}
	}
	if plain != 1 {
		t.Fatalf("%d events have the plain address, want 1", plain)
	}
}

func TestReadableAddressMigrationRenamesOnlyPublishedEvents(t *testing.T) {
	fx := newLifecycleFixture(t)
	title := "Before addresses " + fx.workspaceID[:8]
	first := mustString(t, createEvent(t, fx, title, 1), "id")
	second := mustString(t, createEvent(t, fx, title, 1), "id")
	ended := mustString(t, createEvent(t, fx, title, 1), "id")
	tx, err := fx.app.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(t.Context())
	if _, err := tx.Exec(t.Context(), `
		update events set public_slug = id::text, published_at = now(),
			status = case when id = $3 then 'end_of_night' else 'published' end
		where id = any(array[$1, $2, $3]::uuid[])`, first, second, ended); err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("migrations/000040_readable_event_urls.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(t.Context(), string(migration)); err != nil {
		t.Fatal(err)
	}
	var readable, kept int
	if err := tx.QueryRow(t.Context(), `
		select count(distinct public_slug) filter (where public_slug like 'before-addresses-%' and id <> $3),
		       count(*) filter (where id = $3 and public_slug = id::text)
		from events where id = any(array[$1, $2, $3]::uuid[])`, first, second, ended).Scan(&readable, &kept); err != nil {
		t.Fatal(err)
	}
	if readable != 2 || kept != 1 {
		t.Fatalf("readable = %d, ended events kept = %d", readable, kept)
	}
}
