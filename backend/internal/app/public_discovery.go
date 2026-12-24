package app

import (
	"net/http"
	"time"
)

type publicEventSummaryDTO struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	StartsAt string `json:"startsAt"`
	// TimeZone is the IANA zone of the place where the show happens. Older events have none.
	TimeZone          *string `json:"timeZone"`
	PublicDescription string  `json:"publicDescription"`
	LocationDisplay   string  `json:"locationDisplay"`
	ImageURL          string  `json:"imageUrl,omitempty"`
	WorkspaceName     string  `json:"workspaceName"`
	PricingMode       string  `json:"pricingMode" enum:"free,fixed"`
	TicketPriceCents  int     `json:"ticketPriceCents"`
	TicketCurrency    string  `json:"ticketCurrency"`
	RemainingTickets  int     `json:"remainingTickets"`
	IsFull            bool    `json:"isFull"`
	ApplicationsOpen  bool    `json:"applicationsOpen"`
	Status            string  `json:"status" enum:"published"`
	PublicSlug        string  `json:"publicSlug"`
	PublicURL         string  `json:"publicUrl"`
}

func (a *App) handleListPublicEvents(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeJSON(w, http.StatusOK, []publicEventSummaryDTO{})
		return
	}
	if !a.discovery.enabled() {
		writeJSON(w, http.StatusOK, []publicEventSummaryDTO{})
		return
	}

	query, err := a.discovery.normalizeSearchQuery(r.URL.Query().Get("q"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "search query is too long")
		return
	}

	rows, err := a.db.Query(r.Context(), `
		select e.id, e.title, e.starts_at, e.time_zone, e.public_description, e.location_display, coalesce(e.image_url, ''), w.name,
		       e.ticket_allocation, e.pricing_mode, e.ticket_price_cents, e.ticket_currency,
		       (select count(*) from tickets t where t.event_id = e.id and t.payment_status not in ('cancelled', 'refunded')) as reserved_count,
		       exists (
		         select 1
		         from event_roles er
		         where er.event_id = e.id and er.public = true and er.active = true
		       ) as applications_open,
		       e.public_slug
		from events e
		join workspaces w on w.id = e.workspace_id
		where e.status = 'published' and e.public_slug is not null and `+eventShownSQL+`
		  and `+eventNotOverSQL("$2")+`
		  and (
		    $1 = ''
		    or position($1 in lower(e.title)) > 0
		    or position($1 in lower(coalesce(e.public_description, ''))) > 0
		    or position($1 in lower(coalesce(e.location_display, ''))) > 0
		  )
		order by e.starts_at asc, e.created_at asc
		limit 100
	`, query, a.currentTime())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not list public events")
		return
	}
	defer rows.Close()

	events := make([]publicEventSummaryDTO, 0)
	for rows.Next() {
		var row struct {
			ID, Title, PublicDescription, LocationDisplay, ImageURL, WorkspaceName, PricingMode, TicketCurrency, PublicSlug string
			StartsAt                                                                                                        time.Time
			TimeZone                                                                                                        *string
			TicketAllocation, TicketPriceCents, ReservedCount                                                               int
			ApplicationsOpen                                                                                                bool
		}
		if err := rows.Scan(&row.ID, &row.Title, &row.StartsAt, &row.TimeZone, &row.PublicDescription, &row.LocationDisplay, &row.ImageURL, &row.WorkspaceName, &row.TicketAllocation, &row.PricingMode, &row.TicketPriceCents, &row.TicketCurrency, &row.ReservedCount, &row.ApplicationsOpen, &row.PublicSlug); err != nil {
			writeError(w, http.StatusInternalServerError, "could not read public event")
			return
		}

		remaining := row.TicketAllocation - row.ReservedCount
		if remaining < 0 {
			remaining = 0
		}

		events = append(events, publicEventSummaryDTO{
			ID:                row.ID,
			Title:             row.Title,
			StartsAt:          row.StartsAt.UTC().Format(time.RFC3339Nano),
			TimeZone:          row.TimeZone,
			PublicDescription: row.PublicDescription,
			LocationDisplay:   row.LocationDisplay,
			ImageURL:          row.ImageURL,
			WorkspaceName:     row.WorkspaceName,
			PricingMode:       row.PricingMode,
			TicketPriceCents:  row.TicketPriceCents,
			TicketCurrency:    row.TicketCurrency,
			RemainingTickets:  remaining,
			IsFull:            remaining == 0,
			ApplicationsOpen:  row.ApplicationsOpen,
			Status:            "published",
			PublicSlug:        row.PublicSlug,
			PublicURL:         a.publicEventURL(row.PublicSlug),
		})
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not list public events")
		return
	}

	writeJSON(w, http.StatusOK, events)
}
