package app

import (
	"net/http"
	"testing"
)

func TestEventResponsesMatchGeneratedTypes(t *testing.T) {
	fx := newLifecycleFixture(t)
	draft := createEvent(t, fx, "Typed event", 5)
	eventID := mustString(t, draft, "id")
	assertMatchesAPIType(t, "EventDTO", draft)

	postJSON(t, fx.app, fx.ownerCookie, "/api/events/"+eventID+"/publish", map[string]any{}, http.StatusOK)
	published := getJSON(t, fx.app, fx.ownerCookie, "/api/events/"+eventID, http.StatusOK).JSON.(map[string]any)
	assertMatchesAPIType(t, "EventDTO", published)
	if draft["publicSlug"] != nil || published["publicSlug"] == nil {
		t.Fatalf("publicSlug: draft %v, published %v", draft["publicSlug"], published["publicSlug"])
	}

	slug := mustString(t, published, "publicSlug")
	assertMatchesAPIType(t, "PublicEventDTO", getJSON(t, fx.app, nil, "/api/public/events/"+slug, http.StatusOK).JSON)
	summaries, _ := getJSON(t, fx.app, nil, "/api/public/events", http.StatusOK).JSON.([]any)
	if len(summaries) == 0 {
		t.Fatal("no public events listed")
	}
	for _, summary := range summaries {
		assertMatchesAPIType(t, "PublicEventSummaryDTO", summary)
	}
}
