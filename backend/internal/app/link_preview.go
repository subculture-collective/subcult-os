package app

import (
	"errors"
	"html/template"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
)

// linkPreview is what other apps show when somebody shares the link of a show.
type linkPreview struct {
	Title       string
	Description string
	URL         string
	// Picture is empty for a show without one. Its preview gets the picture of the site.
	Picture string
	Site    string
}

// The tags about the site itself are the same in web/index.html.
var linkPreviewHTML = template.Must(template.New("link-preview").Parse(`<title>{{.Title}} | Subcult OS</title>
<meta name="description" content="{{.Description}}" />
<link rel="canonical" href="{{.URL}}" />
<meta property="og:type" content="website" />
<meta property="og:site_name" content="Subcult OS" />
<meta property="og:title" content="{{.Title}}" />
<meta property="og:description" content="{{.Description}}" />
<meta property="og:url" content="{{.URL}}" />
{{if .Picture}}<meta property="og:image" content="{{.Picture}}" />
{{else}}<meta property="og:image" content="{{.Site}}/og-image.png" />
<meta property="og:image:width" content="1200" />
<meta property="og:image:height" content="630" />
<meta property="og:image:alt" content="Subcult OS. From the plan to the last ticket. Plan, coordinate, run door, settle, archive." />
{{end}}<meta name="twitter:card" content="summary_large_image" />
`))

// handleEventLinkPreview answers with tags for the head of a show's page. The web server puts
// them there, because the apps that show previews do not run the page's script.
func (a *App) handleEventLinkPreview(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	event, err := a.loadPublicEvent(r.Context(), r.PathValue("slug"), true)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "event not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load event")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = linkPreviewHTML.Execute(w, a.eventLinkPreview(event))
}

func (a *App) eventLinkPreview(event eventRow) linkPreview {
	public := a.publicEventDTOFromRow(event)
	when := ""
	// Without a time zone there is no time, as in a ticket email.
	if zone := showLocation(event.TimeZone, nil); zone != nil {
		when = eventEmailTime(event.StartsAt, zone)
	}
	state := "" // The page puts the same words in its title, see web/src/seo.ts.
	switch public.Status {
	case eventStatusCancelled:
		state = "Cancelled: "
	case eventStatusPostponed:
		state, when = "Postponed: ", "No new date yet"
	case publicStatusOver:
		state = "Past show: "
	}
	var parts []string
	for _, part := range []string{when, event.LocationDisplay, event.PublicDescription} {
		if part = strings.Join(strings.Fields(part), " "); part != "" {
			parts = append(parts, part)
		}
	}
	return linkPreview{
		Title:       state + eventEmailTitle(event),
		Description: shortened(strings.Join(parts, " · "), 300),
		URL:         public.PublicURL,
		Picture:     event.ImageURL.String,
		Site:        strings.TrimRight(strings.TrimSpace(a.config.PublicWebURL), "/"),
	}
}

// shortened cuts a text that has more than the given number of characters after a word.
func shortened(text string, most int) string {
	letters := []rune(text)
	if len(letters) <= most {
		return text
	}
	cut := string(letters[:most-1])
	if space := strings.LastIndex(cut, " "); space > 0 {
		cut = cut[:space]
	}
	return cut + "…"
}
