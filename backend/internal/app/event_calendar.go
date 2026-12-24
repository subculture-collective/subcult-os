package app

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
)

// handleEventCalendar answers with a calendar file for a guest. It says nothing about a
// ticket, because people share their calendars.
func (a *App) handleEventCalendar(w http.ResponseWriter, r *http.Request) {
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
	if event.CancelledAt.Valid || event.Status == eventStatusPostponed {
		writeError(w, http.StatusConflict, "this show has no date to come")
		return
	}
	entry := icalEvent{
		// With the same UID, the file of a show that moved updates the entry that is there.
		UID:         "event-" + event.ID + "@" + calendarUIDDomain,
		Revised:     event.UpdatedAt,
		Start:       event.StartsAt,
		Summary:     eventEmailTitle(event),
		Description: strings.TrimSpace(event.PublicDescription + "\n\n" + a.publicEventURL(event.PublicSlug.String)),
		Location:    strings.Join(strings.Fields(event.LocationDisplay), " "),
	}
	if event.EndsAt.Valid {
		entry.End = &event.EndsAt.Time
	}
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	// Inline, because an iPhone then offers to add the show instead of saving a file.
	w.Header().Set("Content-Disposition", `inline; filename="`+event.PublicSlug.String+`.ics"`)
	_, _ = io.WriteString(w, writeICalendar("-//Subcult//Subcult OS shows//EN", []icalEvent{entry}))
}
