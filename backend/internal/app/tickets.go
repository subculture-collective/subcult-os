package app

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// publicStatusOver is what guests read about a published show that is over, until its owner
// closes it.
const publicStatusOver = "over"

type publicEventDTO struct {
	EndsAt   *string `json:"endsAt"`
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	StartsAt string  `json:"startsAt"`
	// TimeZone is the IANA zone of the place where the show happens. Older events have none.
	TimeZone *string `json:"timeZone"`
	// MovedFrom is the first start that the published show had, if it has another one now.
	MovedFrom         *string `json:"movedFrom"`
	PublicDescription string  `json:"publicDescription"`
	LocationDisplay   string  `json:"locationDisplay"`
	ImageURL          *string `json:"imageUrl"`
	PricingMode       string  `json:"pricingMode" enum:"free,fixed"`
	TicketPriceCents  int     `json:"ticketPriceCents"`
	TicketCurrency    string  `json:"ticketCurrency"`
	RefundPolicy      string  `json:"refundPolicy"`
	Status            string  `json:"status" enum:"published,postponed,cancelled,over"`
	PublicSlug        string  `json:"publicSlug"`
	PublicURL         string  `json:"publicUrl"`
	RemainingTickets  int     `json:"remainingTickets"`
	IsFull            bool    `json:"isFull"`
	// ReportEmail is where guests can report the page, if the site has such an address.
	ReportEmail *string `json:"reportEmail"`
}

type ticketDTO struct {
	ID            string  `json:"id"`
	EventID       string  `json:"eventId"`
	Email         string  `json:"email"`
	DisplayName   *string `json:"displayName"`
	Code          string  `json:"code"`
	TicketURL     string  `json:"ticketUrl"`
	Status        string  `json:"status" enum:"reserved,checked_in"`
	PaymentStatus string  `json:"paymentStatus" enum:"free,pending,paid,cancelled,refunded"`
	AmountCents   int     `json:"amountCents"`
	Currency      string  `json:"currency"`
	CheckedInAt   *string `json:"checkedInAt"`
	// EventCancelled means that the show is off, whatever the payment says.
	EventCancelled bool `json:"eventCancelled"`
	// EventPostponed means that the show has no date for now. The ticket stays valid for the new one.
	EventPostponed bool `json:"eventPostponed"`
	// RefundFailed means that the ticket was refunded, but the guest's card did not take the money.
	RefundFailed bool `json:"refundFailed"`
	// PaidBackOutside means that the organizer says they paid the guest back, but not through Stripe.
	PaidBackOutside bool `json:"paidBackOutside"`
	// RefundPolicy is what the guest read when they paid. Free tickets and those from before schema 47 have none.
	RefundPolicy string `json:"refundPolicy"`
	// Show is set only on the guest's own ticket page.
	Show *ticketShowDTO `json:"show"`
}

// ticketShowDTO is the show that a ticket is for.
type ticketShowDTO struct {
	Title    string `json:"title"`
	StartsAt string `json:"startsAt"`
	// TimeZone is the IANA zone of the place where the show happens. Older events have none.
	TimeZone *string `json:"timeZone"`
	// MovedFrom is the start when the guest got the ticket, if the show has another one now.
	MovedFrom       *string `json:"movedFrom"`
	LocationDisplay string  `json:"locationDisplay"`
	// PublicURL is the page of the show, while guests can open it.
	PublicURL *string `json:"publicUrl"`
}

// doorTicketDTO contains only the fields needed to identify an attendee and
// decide admission at the door. It intentionally omits contact, receipt, and
// financial fields from the operator door endpoints.
type doorTicketDTO struct {
	ID                string  `json:"id"`
	Code              string  `json:"code"`
	DisplayName       *string `json:"displayName"`
	AdmissionEligible bool    `json:"admissionEligible"`
	// Refusal tells door staff why the ticket does not give entry. It is null when it does.
	Refusal     *string `json:"refusal"`
	Status      string  `json:"status" enum:"reserved,checked_in"`
	CheckedInAt *string `json:"checkedInAt"`
	// AlreadyCheckedIn is false in the answer to the check-in that admitted the guest, and
	// true whenever a used ticket turns up after that.
	AlreadyCheckedIn bool `json:"alreadyCheckedIn"`
}

type reserveTicketRequest struct {
	Email             string  `json:"email"`
	DisplayName       *string `json:"displayName"`
	PurchaseIntentKey *string `json:"purchaseIntentKey"`
}

// ticketGuest checks who a ticket is for.
func ticketGuest(email string, name *string) (string, *string, error) {
	email, name = normalizeEmail(email), normalizeDisplayName(name)
	if !validEmail(email) {
		return "", nil, refuse(http.StatusBadRequest, "enter a valid email address")
	}
	if name != nil && len(*name) > maxDisplayNameBytes {
		return "", nil, refuse(http.StatusBadRequest, "name is too long")
	}
	return email, name, nil
}

// testTicketEmail holds a test ticket that names no address. No mail can reach it.
const testTicketEmail = "test-ticket@subcult.local"

type createTestTicketRequest struct {
	Email       string  `json:"email"`
	DisplayName *string `json:"displayName"`
}

type ticketRow struct {
	ID            string
	EventID       string
	Email         string
	DisplayName   sql.NullString
	Code          string
	Status        string
	PaymentStatus string
	AmountCents   int
	Currency      string
	CheckedInAt   sql.NullTime
	// Only loadTicketByCode sets these.
	EventCancelled  bool
	EventPostponed  bool
	RefundFailed    bool
	PaidBackOutside bool
	RefundPolicy    string
	Show            *ticketShowDTO
}

type reservedTicketResponse struct {
	ticketDTO
	TicketURL string `json:"ticketUrl"`
}

type paidReservationResponse struct {
	TicketID          string `json:"ticketId"`
	TicketCode        string `json:"ticketCode"`
	TicketURL         string `json:"ticketUrl"`
	CheckoutSessionID string `json:"checkoutSessionId"`
	CheckoutURL       string `json:"checkoutUrl"`
	CheckoutStatus    string `json:"checkoutStatus" enum:"ready,paid,pending_reconciliation,expired,reconciliation_required"`
}

func (a *App) handlePublicEvent(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	event, err := a.loadPublicEvent(r.Context(), r.PathValue("slug"), true)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "event not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not load event")
		return
	}
	writeJSON(w, http.StatusOK, a.publicEventDTOFromRow(event))
}

func (a *App) publicEventDTOFromRow(event eventRow) publicEventDTO {
	status := event.Status
	remaining := ticketJourneyCapacity(event.TicketAllocation, event.ReservedCount)
	full := ticketJourneyIsFull(event.TicketAllocation, event.ReservedCount)
	if event.CancelledAt.Valid {
		status = eventStatusCancelled // Closing does not change what guests should read.
	} else if status == eventStatusPublished && event.isOver(a.currentTime()) {
		status = publicStatusOver
	}
	if status != eventStatusPublished {
		remaining, full = 0, true // Nothing is on sale.
	}
	slug := event.PublicSlug.String
	return publicEventDTO{
		EndsAt:            nullableTimeString(event.EndsAt),
		ID:                event.ID,
		Title:             event.Title,
		StartsAt:          event.StartsAt.UTC().Format(time.RFC3339Nano),
		TimeZone:          nullableString(event.TimeZone),
		MovedFrom:         nullableTimeString(event.MovedFrom),
		PublicDescription: event.PublicDescription,
		LocationDisplay:   event.LocationDisplay,
		ImageURL:          nullableString(event.ImageURL),
		PricingMode:       event.PricingMode,
		TicketPriceCents:  event.TicketPriceCents,
		TicketCurrency:    event.TicketCurrency,
		RefundPolicy:      event.refundPolicy(),
		Status:            status,
		PublicSlug:        slug,
		PublicURL:         a.publicEventURL(slug),
		RemainingTickets:  remaining,
		IsFull:            full,
		ReportEmail:       nullableString(sql.NullString{String: a.config.ReportEmail, Valid: a.config.ReportEmail != ""}),
	}
}

func (a *App) handleReserveTicket(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}

	var req reserveTicketRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	email, displayName, err := ticketGuest(req.Email, req.DisplayName)
	if err != nil {
		writeCommandError(w, err, "could not read the guest")
		return
	}

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not start transaction")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	event, err := lockEventForTickets(r.Context(), tx, freeTicket, r.PathValue("slug"))
	if err != nil {
		writeTicketRefusal(w, err)
		return
	}
	ticket, err := takeTicket(r.Context(), tx, event, freeTicket, email, displayName, a.currentTime())
	if err != nil {
		writeTicketRefusal(w, err)
		return
	}

	ticketURL := a.publicTicketURL(ticket.Code)
	body := fmt.Sprintf("Your ticket for %s\n\n%sView your ticket: %s", event.Title, whenAndWhere(event.StartsAt, event.TimeZone, event.LocationDisplay), ticketURL)
	txCtx := context.WithValue(r.Context(), txContextKey{}, tx)
	if err := a.audit(txCtx, "", "ticket.reserved", "ticket", ticket.ID, map[string]any{
		"eventId":     event.ID,
		"email":       email,
		"displayName": displayName,
		"ticketUrl":   ticketURL,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "could not record audit")
		return
	}
	if _, err := a.enqueueEmail(txCtx, consentPurposeTransactional, outgoingEmail{Recipient: email, Subject: "Your ticket for " + event.Title, Body: body, RelatedType: "ticket", RelatedID: ticket.ID}); err != nil {
		writeError(w, http.StatusInternalServerError, "could not enqueue ticket email")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save ticket")
		return
	}

	writeJSON(w, http.StatusOK, reservedTicketResponse{ticketDTO: a.ticketDTOFromRow(ticket), TicketURL: ticketURL})
}

// whenAndWhere tells a guest when and where the show is. An event without a time zone gives
// no time, because the wrong hour is worse than none: the ticket page shows it in the
// reader's own zone.
func whenAndWhere(startsAt time.Time, timeZone sql.NullString, location string) string {
	lines := ""
	if zone := showLocation(timeZone, nil); zone != nil {
		lines = eventEmailTime(startsAt, zone) + "\n"
	}
	if place := strings.Join(strings.Fields(location), " "); place != "" {
		lines += place + "\n"
	}
	if lines != "" {
		lines += "\n"
	}
	return lines
}

func (a *App) handleCreatePaidReservation(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	if a.payments == nil {
		writeError(w, http.StatusServiceUnavailable, "payment provider unavailable")
		return
	}

	var req reserveTicketRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	email, displayName, err := ticketGuest(req.Email, req.DisplayName)
	if err != nil {
		writeCommandError(w, err, "could not read the guest")
		return
	}
	purchaseIntentKey := uuid.NewString()
	if req.PurchaseIntentKey != nil {
		if strings.TrimSpace(*req.PurchaseIntentKey) == "" {
			writeError(w, http.StatusBadRequest, "invalid purchase intent")
			return
		}
		parsed, err := uuid.Parse(strings.TrimSpace(*req.PurchaseIntentKey))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid purchase intent")
			return
		}
		purchaseIntentKey = parsed.String()
	}
	displayNameValue := ""
	if displayName != nil {
		displayNameValue = *displayName
	}

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not start transaction")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	event, err := lockEventForTickets(r.Context(), tx, paidTicket, r.PathValue("slug"))
	if err != nil {
		writeTicketRefusal(w, err)
		return
	}
	if existing, found, err := loadPaidPurchaseIntent(r.Context(), tx, purchaseIntentKey); err != nil {
		writeError(w, http.StatusInternalServerError, "could not load purchase intent")
		return
	} else if found {
		if existing.EventID != event.ID || existing.Email != email || existing.DisplayName != displayNameValue || existing.AmountCents != event.TicketPriceCents || !strings.EqualFold(existing.Currency, event.TicketCurrency) {
			writeError(w, http.StatusConflict, "purchase intent conflicts with an existing checkout")
			return
		}
		status, response := existing.response(a.publicTicketURL(existing.TicketCode))
		writeJSON(w, status, response)
		return
	}
	accountID, err := a.paidTicketAccount(r.Context(), tx, event.WorkspaceID)
	if err != nil {
		if errors.As(err, new(commandRefusal)) {
			writeError(w, http.StatusConflict, ticketsNotOnSale)
			return
		}
		writeError(w, http.StatusInternalServerError, "could not check the workspace's payments")
		return
	}
	ticket, err := takeTicket(r.Context(), tx, event, paidTicket, email, displayName, a.currentTime())
	if err != nil {
		writeTicketRefusal(w, err)
		return
	}

	// Commit the local authority to create a checkout before making an
	// irreversible provider call.  This reservation is retained if the call or
	// its follow-up persistence is ambiguous.
	ticketURL := a.publicTicketURL(ticket.Code)
	request, err := openCheckoutAttempt(r.Context(), tx, checkoutSessionRequest{
		AccountID:    accountID,
		TicketID:     ticket.ID,
		EventID:      event.ID,
		EventTitle:   event.Title,
		AmountCents:  event.TicketPriceCents,
		Currency:     event.TicketCurrency,
		SuccessURL:   ticketURL + "?checkout=success",
		CancelURL:    a.publicEventURL(a.publicSlugValue(event)) + "?checkout=cancelled",
		RefundPolicy: event.refundPolicy(),
	}, purchaseIntentKey)
	if err != nil {
		var databaseError *pgconn.PgError
		if errors.As(err, &databaseError) && databaseError.Code == "23505" {
			writeError(w, http.StatusConflict, "purchase intent conflicts with an existing checkout")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not create checkout attempt")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save ticket")
		return
	}

	attemptID := request.CheckoutAttemptID
	checkout, err := a.payments.CreateCheckoutSession(r.Context(), request)
	if err != nil || strings.TrimSpace(checkout.ID) == "" || strings.TrimSpace(checkout.URL) == "" {
		a.markCheckoutAttemptUnknown(r.Context(), attemptID, "provider_unknown")
		if errors.Is(err, errAccountGone) {
			// Stop selling now rather than when the provider's notice arrives.
			if err := a.checkPaymentAccount(r.Context(), accountID); err != nil {
				log.Print("could not check a payment account that refused a checkout")
			}
		}
		writeError(w, http.StatusBadGateway, "could not create checkout session")
		return
	}

	bindTx, err := a.db.Begin(r.Context())
	if err != nil {
		a.markCheckoutAttemptUnknown(r.Context(), attemptID, "persistence_failed")
		writeError(w, http.StatusInternalServerError, "could not save checkout session")
		return
	}
	defer func() { _ = bindTx.Rollback(r.Context()) }()
	var lockedTicketID string
	if err := bindTx.QueryRow(r.Context(), `
		select id from tickets
		where id = $1 and payment_status = 'pending' and stripe_checkout_session_id is null
		for update
	`, ticket.ID).Scan(&lockedTicketID); err != nil {
		_ = bindTx.Rollback(r.Context())
		var alreadyPaid bool
		if lookupErr := a.db.QueryRow(r.Context(), `select exists (select 1 from tickets where id = $1 and payment_status = 'paid' and stripe_checkout_session_id = $2)`, ticket.ID, checkout.ID).Scan(&alreadyPaid); lookupErr == nil && alreadyPaid {
			writeJSON(w, http.StatusOK, paidReservationResponse{TicketID: ticket.ID, TicketCode: ticket.Code, TicketURL: ticketURL, CheckoutSessionID: checkout.ID, CheckoutURL: checkout.URL, CheckoutStatus: "paid"})
			return
		}
		a.markCheckoutAttemptUnknown(r.Context(), attemptID, "persistence_failed")
		writeError(w, http.StatusInternalServerError, "could not save checkout session")
		return
	}
	if err := attachCheckout(r.Context(), bindTx, ticket.ID, attemptID, checkout); err != nil {
		_ = bindTx.Rollback(r.Context())
		a.markCheckoutAttemptUnknown(r.Context(), attemptID, "persistence_failed")
		writeError(w, http.StatusInternalServerError, "could not save checkout session")
		return
	}
	txCtx := context.WithValue(r.Context(), txContextKey{}, bindTx)
	if err := a.audit(txCtx, "", "ticket.payment_started", "ticket", ticket.ID, map[string]any{
		"eventId":               event.ID,
		"email":                 email,
		"displayName":           displayName,
		"amountCents":           event.TicketPriceCents,
		"currency":              event.TicketCurrency,
		"paymentStatus":         "pending",
		"stripeCheckoutSession": checkout.ID,
	}); err != nil {
		_ = bindTx.Rollback(r.Context())
		a.markCheckoutAttemptUnknown(r.Context(), attemptID, "persistence_failed")
		writeError(w, http.StatusInternalServerError, "could not record audit")
		return
	}
	if err := bindTx.Commit(r.Context()); err != nil {
		a.markCheckoutAttemptUnknown(r.Context(), attemptID, "persistence_failed")
		writeError(w, http.StatusInternalServerError, "could not save ticket")
		return
	}

	writeJSON(w, http.StatusOK, paidReservationResponse{TicketID: ticket.ID, TicketCode: ticket.Code, TicketURL: ticketURL, CheckoutSessionID: checkout.ID, CheckoutURL: checkout.URL, CheckoutStatus: "ready"})
}

type paidPurchaseIntent struct {
	EventID, Email, DisplayName, TicketID, TicketCode, Currency, Status, SessionID, CheckoutURL string
	AmountCents                                                                                 int
}

// loadPaidPurchaseIntent locks an existing purchase command before capacity is
// considered. A retry never invokes the provider: creating and unknown work
// remains pending reconciliation because its external outcome is uncertain.
func loadPaidPurchaseIntent(ctx context.Context, tx pgx.Tx, key string) (paidPurchaseIntent, bool, error) {
	var intent paidPurchaseIntent
	var ticketID string
	err := tx.QueryRow(ctx, `select ticket_id from payment_checkout_attempts where purchase_intent_key = $1`, key).Scan(&ticketID)
	if errors.Is(err, pgx.ErrNoRows) {
		return paidPurchaseIntent{}, false, nil
	}
	if err != nil {
		return paidPurchaseIntent{}, false, err
	}
	if err := tx.QueryRow(ctx, `
		select event_id, email, coalesce(display_name, ''), id, code, amount_cents, currency
		from tickets where id = $1 for update
	`, ticketID).Scan(&intent.EventID, &intent.Email, &intent.DisplayName, &intent.TicketID, &intent.TicketCode, &intent.AmountCents, &intent.Currency); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return paidPurchaseIntent{}, false, nil
		}
		return paidPurchaseIntent{}, false, err
	}
	err = tx.QueryRow(ctx, `
		select status, coalesce(provider_session_id, ''), coalesce(provider_checkout_url, '')
		from payment_checkout_attempts where purchase_intent_key = $1 and ticket_id = $2 for update
	`, key, ticketID).Scan(&intent.Status, &intent.SessionID, &intent.CheckoutURL)
	return intent, err == nil, err
}

func (intent paidPurchaseIntent) response(ticketURL string) (int, paidReservationResponse) {
	response := paidReservationResponse{TicketID: intent.TicketID, TicketCode: intent.TicketCode, TicketURL: ticketURL, CheckoutSessionID: intent.SessionID}
	switch intent.Status {
	case "ready":
		if intent.CheckoutURL != "" {
			response.CheckoutURL, response.CheckoutStatus = intent.CheckoutURL, "ready"
			return http.StatusOK, response
		}
	case "fulfilled":
		response.CheckoutStatus = "paid"
		return http.StatusOK, response
	case "expired":
		response.CheckoutStatus = "expired"
		return http.StatusConflict, response
	case "anomalous":
		response.CheckoutStatus = "reconciliation_required"
		return http.StatusConflict, response
	}
	response.CheckoutStatus = "pending_reconciliation"
	return http.StatusAccepted, response
}

func (a *App) handleGetTicket(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	ticket, err := a.loadTicketByCode(r.Context(), r.PathValue("code"))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "ticket not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not load ticket")
		return
	}
	writeJSON(w, http.StatusOK, a.ticketDTOFromRow(ticket))
}

func (a *App) handleCreateTestTicket(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}

	var req createTestTicketRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if strings.TrimSpace(req.Email) == "" {
		req.Email = testTicketEmail
	}
	email, displayName, err := ticketGuest(req.Email, req.DisplayName)
	if err != nil {
		writeCommandError(w, err, "could not read the guest")
		return
	}
	if displayName == nil {
		value := "Test Ticket"
		displayName = &value
	}

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not start transaction")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	event, err := lockEventForTickets(r.Context(), tx, testTicket, r.PathValue("eventID"))
	if err != nil {
		writeTicketRefusal(w, err)
		return
	}
	actorID, ok := a.requirePersonID(r)
	if !ok || authorizeWith(r.Context(), tx, actorID, event.WorkspaceID, permCoordinate) != nil {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	ticket, err := takeTicket(r.Context(), tx, event, testTicket, email, displayName, a.currentTime())
	if err != nil {
		writeTicketRefusal(w, err)
		return
	}
	txCtx := context.WithValue(r.Context(), txContextKey{}, tx)
	if err := a.audit(txCtx, actorID, "ticket.test_created", "ticket", ticket.ID, map[string]any{
		"eventId": event.ID,
		"email":   email,
		"code":    ticket.Code,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "could not record audit")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save test ticket")
		return
	}

	writeJSON(w, http.StatusOK, a.ticketDTOFromRow(ticket))
}

func (a *App) handleDoorTicketSearch(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	event, err := a.loadEventDetails(r.Context(), r.PathValue("eventID"))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "event not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not load event")
		return
	}
	if _, _, ok := a.doorActor(r, event, a.db); !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}

	query := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("query")))
	if query == "" && r.Context().Value(doorLinkKey{}) == nil {
		writeJSON(w, http.StatusOK, []doorTicketDTO{})
		return
	}

	_, isLink := r.Context().Value(doorLinkKey{}).(string)
	if isLink && (len([]rune(query)) < 3 || len(query) > 128) {
		writeError(w, http.StatusBadRequest, "use at least three characters of a name or ticket code")
		return
	}
	// Abandoned checkouts and refunds would fill a list of names, so a ticket that no longer
	// gives entry is found only by its full code.
	rows, err := a.db.Query(r.Context(), `
		select id, event_id, email, display_name, code, status, payment_status, amount_cents, currency, checked_in_at
		from tickets
		where event_id = $1
		  and (code = $4 or (payment_status in ('free', 'paid') and (
			(not $3 and lower(email) like '%' || $2 || '%')
			or strpos(lower(coalesce(display_name, '')), $2) > 0
			or (not $3 and strpos(lower(code), $2) > 0)
		  )))
		order by created_at desc
		limit case when $3 then 20 else null end
	`, event.ID, query, isLink, strings.TrimSpace(r.URL.Query().Get("query")))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not search tickets")
		return
	}
	defer rows.Close()

	tickets := make([]doorTicketDTO, 0)
	for rows.Next() {
		var ticket ticketRow
		if err := rows.Scan(&ticket.ID, &ticket.EventID, &ticket.Email, &ticket.DisplayName, &ticket.Code, &ticket.Status, &ticket.PaymentStatus, &ticket.AmountCents, &ticket.Currency, &ticket.CheckedInAt); err != nil {
			writeError(w, http.StatusInternalServerError, "could not search tickets")
			return
		}
		tickets = append(tickets, a.doorTicketDTOFromRow(event, ticket, isLink))
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not search tickets")
		return
	}
	if _, _, ok := a.doorActor(r, event, a.db); !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}

	writeJSON(w, http.StatusOK, tickets)
}

func (a *App) handleDoorCheckIn(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	event, err := a.loadEventDetails(r.Context(), r.PathValue("eventID"))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "event not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not load event")
		return
	}
	_, _, ok := a.doorActor(r, event, a.db)
	if !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}

	var req struct {
		Code     string `json:"code"`
		TicketID string `json:"ticketId"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	// A door link admits a searched guest by ticket ID, because its search
	// results carry no code.
	_, isLink := r.Context().Value(doorLinkKey{}).(string)
	lookup, key := "code", strings.TrimSpace(req.Code)
	if isLink && key == "" && validUUID(req.TicketID) {
		lookup, key = "id", req.TicketID
	}
	if key == "" {
		writeError(w, http.StatusBadRequest, "code is required")
		return
	}

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not start transaction")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	var ticket ticketRow
	err = tx.QueryRow(r.Context(), `
		select id, event_id, email, display_name, code, status, payment_status, amount_cents, currency, checked_in_at
		from tickets
		where `+lookup+` = $1
		for update
	`, key).Scan(&ticket.ID, &ticket.EventID, &ticket.Email, &ticket.DisplayName, &ticket.Code, &ticket.Status, &ticket.PaymentStatus, &ticket.AmountCents, &ticket.Currency, &ticket.CheckedInAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "ticket not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not load ticket")
		return
	}
	if ticket.EventID != event.ID {
		writeError(w, http.StatusConflict, "ticket not found for this event")
		return
	}
	actorID, linkID, ok := a.doorActor(r, event, tx)
	if !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	// Read again under a lock, because the owner may have cancelled or postponed the show since.
	if err := tx.QueryRow(r.Context(), `select status, cancelled_at from events where id = $1 for share`, event.ID).Scan(&event.Status, &event.CancelledAt); err != nil {
		writeError(w, http.StatusInternalServerError, "could not load event")
		return
	}
	if refusal := doorRefusal(event, ticket.PaymentStatus); refusal != nil {
		writeError(w, http.StatusConflict, *refusal)
		return
	}
	if ticketJourneyIsCheckedIn(ticket.Status) {
		if linkID != "" {
			writeError(w, http.StatusConflict, "already checked in")
			return
		}
		if err := tx.Commit(r.Context()); err != nil {
			writeError(w, http.StatusInternalServerError, "could not save check-in")
			return
		}
		writeJSON(w, http.StatusOK, a.doorTicketDTOFromRow(event, ticket, isLink))
		return
	}

	checkedInAt := time.Now().UTC()
	if err := tx.QueryRow(r.Context(), `
		update tickets
		set status = 'checked_in',
		    checked_in_at = $2,
		    checked_in_by_person_id = nullif($3,'')::uuid,
		    checked_in_by_door_link_id = nullif($4,'')::uuid
		where id = $1
		returning checked_in_at
	`, ticket.ID, checkedInAt, actorID, linkID).Scan(&ticket.CheckedInAt); err != nil {
		writeError(w, http.StatusInternalServerError, "could not check in ticket")
		return
	}
	ticket.Status = "checked_in"
	if ticket.CheckedInAt.Valid {
		checkedInAt = ticket.CheckedInAt.Time.UTC()
	}
	ticket.CheckedInAt = sql.NullTime{Time: checkedInAt, Valid: true}
	txCtx := context.WithValue(r.Context(), txContextKey{}, tx)
	if err := a.audit(txCtx, actorID, "ticket.checked_in", "ticket", ticket.ID, map[string]any{
		"eventId":    event.ID,
		"code":       ticket.Code,
		"doorLinkId": linkID,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "could not record audit")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save check-in")
		return
	}

	admitted := a.doorTicketDTOFromRow(event, ticket, isLink)
	admitted.AlreadyCheckedIn = false
	writeJSON(w, http.StatusOK, admitted)
}

// publicEventAddress finds the event e a public link names in $1: by its readable
// address or by its ID.
const publicEventAddress = `(e.public_slug = $1::text or e.id = (case
	when $1::text ~* '^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$' then $1::text::uuid end))`

// eventShownSQL leaves out the pages that the person who runs the site has taken down.
var eventShownSQL = `(e.hidden_reason is null and not ` + inBlockedWorkspaceSQL("e.workspace_id") + `)`

// publicEventMatch is publicEventAddress for guests, who cannot open a page taken down.
var publicEventMatch = publicEventAddress + ` and ` + eventShownSQL

// eventOffSQL finds the shows that do not happen as planned. Their page stays for the guests.
const eventOffSQL = `(e.status = 'postponed' or e.cancelled_at is not null)`

// loadPublicEvent finds a published event by its public address. With orOff it also finds
// one that is over, postponed or cancelled, even after its owner closed it: guests may still
// look for it.
func (a *App) loadPublicEvent(ctx context.Context, slug string, orOff bool) (eventRow, error) {
	var row eventRow
	if slug == "" {
		return row, pgx.ErrNoRows
	}
	if err := a.db.QueryRow(ctx, `
		select e.id, e.workspace_id, e.title, e.starts_at, e.ends_at, e.time_zone, e.public_description, e.location_display, e.image_url,
		       e.ticket_allocation, e.pricing_mode, e.ticket_price_cents, e.ticket_currency, e.refund_note, e.status, e.cancelled_at, e.public_slug,
		       (select count(*) from tickets t where t.event_id = e.id and t.payment_status not in ('cancelled', 'refunded')) as reserved_count,
		       (select count(*) from tickets t where t.event_id = e.id and t.status = 'checked_in' and t.payment_status <> 'cancelled') as checked_in_count,
		       `+movedFromSQL("'-infinity'")+`, e.updated_at
		from events e
		where `+publicEventMatch+`
		  and (e.status = 'published' or ($2 and `+eventOffSQL+`))
	`, slug, orOff).Scan(&row.ID, &row.WorkspaceID, &row.Title, &row.StartsAt, &row.EndsAt, &row.TimeZone, &row.PublicDescription, &row.LocationDisplay, &row.ImageURL, &row.TicketAllocation, &row.PricingMode, &row.TicketPriceCents, &row.TicketCurrency, &row.RefundNote, &row.Status, &row.CancelledAt, &row.PublicSlug, &row.ReservedCount, &row.CheckedInCount, &row.MovedFrom, &row.UpdatedAt); err != nil {
		return eventRow{}, err
	}
	if !orOff && row.isOver(a.currentTime()) {
		return eventRow{}, pgx.ErrNoRows
	}
	return row, nil
}

// loadTicketByCode loads a ticket for its guest. A refund after the event closed does not
// change the ticket, and one can still fail after it did, so what the guest reads about the
// money comes from the refunds themselves. Refunds from before schema 45 have no row.
func (a *App) loadTicketByCode(ctx context.Context, code string) (ticketRow, error) {
	row := ticketRow{Show: &ticketShowDTO{}}
	var startsAt time.Time
	var movedFrom sql.NullTime
	var slug sql.NullString
	if code == "" {
		return row, pgx.ErrNoRows
	}
	if err := a.db.QueryRow(ctx, `
		select t.id, t.event_id, t.email, t.display_name, t.code, t.status,
		       case when t.payment_status = 'paid' and r.settled >= t.amount_cents then 'refunded' else t.payment_status end,
		       t.amount_cents, t.currency, t.checked_in_at, e.cancelled_at is not null, e.status = 'postponed',
		       coalesce(t.payment_status = 'refunded' and r.settled < t.amount_cents and not r.paid_back, false),
		       coalesce(r.paid_back, false), t.refund_policy, e.title, e.starts_at, e.time_zone, `+movedFromSQL("t.created_at")+`, e.location_display,
		       case when `+eventShownSQL+` and (e.status = 'published' or `+eventOffSQL+`) then e.public_slug end
		from tickets t
		join events e on e.id = t.event_id
		cross join lateral (
			select case when count(*) > 0 then coalesce(sum(amount_cents) filter (where status = 'succeeded'), 0) end as settled,
			       bool_or(status = 'paid_back') as paid_back
			from ticket_refunds where ticket_id = t.id
		) r
		where t.code = $1
	`, code).Scan(&row.ID, &row.EventID, &row.Email, &row.DisplayName, &row.Code, &row.Status, &row.PaymentStatus, &row.AmountCents, &row.Currency, &row.CheckedInAt, &row.EventCancelled, &row.EventPostponed, &row.RefundFailed, &row.PaidBackOutside, &row.RefundPolicy, &row.Show.Title, &startsAt, &row.Show.TimeZone, &movedFrom, &row.Show.LocationDisplay, &slug); err != nil {
		return ticketRow{}, err
	}
	row.Show.StartsAt, row.Show.MovedFrom = startsAt.UTC().Format(time.RFC3339Nano), nullableTimeString(movedFrom)
	if slug.Valid {
		page := a.publicEventURL(slug.String)
		row.Show.PublicURL = &page
	}
	return row, nil
}

func (a *App) publicTicketURL(code string) string {
	base := strings.TrimRight(strings.TrimSpace(a.config.PublicWebURL), "/")
	if base == "" {
		return "/tickets/" + code
	}
	return base + "/tickets/" + code
}

func (a *App) ticketDTOFromRow(row ticketRow) ticketDTO {
	dto := ticketDTO{
		ID:            row.ID,
		EventID:       row.EventID,
		Email:         row.Email,
		Code:          row.Code,
		TicketURL:     a.publicTicketURL(row.Code),
		Status:        row.Status,
		PaymentStatus: row.PaymentStatus,
		AmountCents:   row.AmountCents,
		Currency:      row.Currency,
		DisplayName:   nil,
		CheckedInAt:   nil,

		EventCancelled:  row.EventCancelled,
		EventPostponed:  row.EventPostponed,
		RefundFailed:    row.RefundFailed,
		PaidBackOutside: row.PaidBackOutside,
		RefundPolicy:    row.RefundPolicy,
		Show:            row.Show,
	}
	if row.DisplayName.Valid {
		dto.DisplayName = &row.DisplayName.String
	}
	if row.CheckedInAt.Valid {
		value := row.CheckedInAt.Time.UTC().Format(time.RFC3339Nano)
		dto.CheckedInAt = &value
	}
	return dto
}

// doorRefusal says why a ticket does not give entry, or nil when it does.
func doorRefusal(event eventRow, paymentStatus string) *string {
	var refusal string
	switch {
	case event.CancelledAt.Valid:
		refusal = "This show was cancelled, so nobody can be checked in."
	case event.Status == eventStatusPostponed:
		refusal = "This show is postponed, so nobody can be checked in."
	case eventStatusIsClosed(event.Status):
		refusal = "This event is closed, so nobody else can be checked in."
	case ticketJourneyCanCheckIn(paymentStatus):
		return nil
	case ticketJourneyIsPaymentPending(paymentStatus):
		refusal = "The payment for this ticket has not arrived. If the guest just paid, search again in a minute."
	default:
		refusal = "This ticket was cancelled or refunded, or was never paid for."
	}
	return &refusal
}

// doorTicketDTOFromRow leaves the code out for a door link. The code is the
// guest's own credential: GET /api/tickets/{code} answers with their email.
func (a *App) doorTicketDTOFromRow(event eventRow, row ticketRow, isLink bool) doorTicketDTO {
	code := row.Code
	if isLink {
		code = ""
	}
	refusal := doorRefusal(event, row.PaymentStatus)
	return doorTicketDTO{
		ID:                row.ID,
		Code:              code,
		DisplayName:       nullableString(row.DisplayName),
		AdmissionEligible: refusal == nil,
		Refusal:           refusal,
		Status:            row.Status,
		CheckedInAt:       nullableTimeString(row.CheckedInAt),
		AlreadyCheckedIn:  ticketJourneyIsCheckedIn(row.Status),
	}
}

func newTicketCode() (string, error) {
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}
