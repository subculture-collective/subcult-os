package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/stripe/stripe-go/v85"
	"github.com/stripe/stripe-go/v85/webhook"
)

type checkoutSessionRequest struct {
	// AccountID is the organizer's account to charge on, or "" for the platform's.
	AccountID              string
	TicketID               string
	EventID                string
	CheckoutAttemptID      string
	ProviderIdempotencyKey string
	EventTitle             string
	AmountCents            int
	Currency               string
	SuccessURL             string
	CancelURL              string
	// RefundPolicy is shown beside the button that pays. Requests from before schema 47 have none.
	RefundPolicy string
	ExpiresAt    time.Time
}

type checkoutSessionResponse struct {
	ID  string
	URL string
}

// paymentProvider takes payments on the platform's account, or on an organizer's
// when it is given that account's ID. It answers errAccountGone when it may no
// longer use the organizer's.
type paymentProvider interface {
	CreateCheckoutSession(ctx context.Context, req checkoutSessionRequest) (checkoutSessionResponse, error)
	// EndCheckoutSession stops a checkout from being paid and says whether it
	// already was. accountID is where the checkout was made.
	EndCheckoutSession(ctx context.Context, accountID, sessionID string) (checkoutOutcome, error)
	// CheckoutForPayment names the checkout that took a payment on an account, or
	// returns "" when no checkout did.
	CheckoutForPayment(ctx context.Context, accountID, paymentID string) (string, error)
	// RefundCheckout returns a checkout's whole payment to the guest. It answers a
	// refundRefusal when no refund was made; after any other error one may exist.
	RefundCheckout(ctx context.Context, req refundRequest) error
	// CheckoutRefunds lists every refund of a checkout's payment, newest first.
	CheckoutRefunds(ctx context.Context, accountID, sessionID string) ([]paymentRefund, error)
	// CreateAccount opens an account for an organizer and returns its ID.
	CreateAccount(ctx context.Context, req paymentAccountRequest) (string, error)
	// AccountSetupURL returns a page where the organizer enters their details. It
	// sends them to returnURL when they leave, or to expiredURL if it no longer
	// works. Neither says that the account is ready.
	AccountSetupURL(ctx context.Context, accountID, returnURL, expiredURL string) (string, error)
	AccountStatus(ctx context.Context, accountID string) (paymentAccountStatus, error)
}

type webhookTicketRow struct {
	ID                      string
	EventID                 string
	Email                   string
	Code                    string
	AmountCents             int
	Currency                string
	EventTitle              string
	StartsAt                time.Time
	TimeZone                sql.NullString
	Location                string
	PaymentStatus           string
	StripeCheckoutSessionID string
	EventStatus             string
	RefundPolicy            string
}

type stripePaymentProvider struct {
	client *stripe.Client
}

func newStripePaymentProvider(secretKey string) paymentProvider {
	secretKey = strings.TrimSpace(secretKey)
	if secretKey == "" {
		return nil
	}
	return &stripePaymentProvider{client: stripe.NewClient(secretKey)}
}

func (p *stripePaymentProvider) CreateCheckoutSession(ctx context.Context, req checkoutSessionRequest) (checkoutSessionResponse, error) {
	if p == nil || p.client == nil {
		return checkoutSessionResponse{}, fmt.Errorf("stripe provider unavailable")
	}
	if strings.TrimSpace(req.TicketID) == "" || strings.TrimSpace(req.EventID) == "" || strings.TrimSpace(req.CheckoutAttemptID) == "" || strings.TrimSpace(req.ProviderIdempotencyKey) == "" || strings.TrimSpace(req.EventTitle) == "" {
		return checkoutSessionResponse{}, fmt.Errorf("invalid checkout session request")
	}
	if req.AmountCents <= 0 {
		return checkoutSessionResponse{}, fmt.Errorf("invalid checkout amount")
	}
	if strings.TrimSpace(req.Currency) == "" || strings.TrimSpace(req.SuccessURL) == "" || strings.TrimSpace(req.CancelURL) == "" {
		return checkoutSessionResponse{}, fmt.Errorf("invalid checkout urls or currency")
	}

	params := &stripe.CheckoutSessionCreateParams{
		Mode:               stripe.String(string(stripe.CheckoutSessionModePayment)),
		PaymentMethodTypes: []*string{stripe.String("card")},
		SuccessURL:         stripe.String(req.SuccessURL),
		CancelURL:          stripe.String(req.CancelURL),
		ClientReferenceID:  stripe.String(req.TicketID),
		Metadata: map[string]string{
			"ticket_id":           req.TicketID,
			"event_id":            req.EventID,
			"checkout_attempt_id": req.CheckoutAttemptID,
		},
		LineItems: []*stripe.CheckoutSessionCreateLineItemParams{{
			Quantity: stripe.Int64(1),
			PriceData: &stripe.CheckoutSessionCreateLineItemPriceDataParams{
				Currency:    stripe.String(strings.ToLower(strings.TrimSpace(req.Currency))),
				UnitAmount:  stripe.Int64(int64(req.AmountCents)),
				ProductData: &stripe.CheckoutSessionCreateLineItemPriceDataProductDataParams{Name: stripe.String(req.EventTitle)},
			},
		}},
	}
	if req.RefundPolicy != "" {
		params.CustomText = &stripe.CheckoutSessionCreateCustomTextParams{Submit: &stripe.CheckoutSessionCreateCustomTextSubmitParams{Message: stripe.String(req.RefundPolicy)}}
	}
	if !req.ExpiresAt.IsZero() {
		params.ExpiresAt = stripe.Int64(req.ExpiresAt.Unix())
	}
	params.SetIdempotencyKey(req.ProviderIdempotencyKey)
	onAccount(&params.Params, req.AccountID)

	session, err := p.client.V1CheckoutSessions.Create(ctx, params)
	if err != nil {
		// Stripe answers a repeated request from its records before it checks the
		// end time. A complaint about that time means there was no such record.
		var refused *stripe.Error
		if errors.As(err, &refused) && refused.HTTPStatusCode == http.StatusBadRequest && refused.Type == stripe.ErrorTypeInvalidRequest && refused.Param == "expires_at" {
			return checkoutSessionResponse{}, errCheckoutNeverCreated
		}
		return checkoutSessionResponse{}, stripeChargeError(req.AccountID, err)
	}
	return checkoutSessionResponse{ID: session.ID, URL: session.URL}, nil
}

func (p *stripePaymentProvider) EndCheckoutSession(ctx context.Context, accountID, sessionID string) (checkoutOutcome, error) {
	if p == nil || p.client == nil {
		return checkoutOutcome{}, fmt.Errorf("stripe provider unavailable")
	}
	expire := &stripe.CheckoutSessionExpireParams{}
	onAccount(&expire.Params, accountID)
	session, err := p.client.V1CheckoutSessions.Expire(ctx, sessionID, expire)
	if err != nil {
		// Stripe refuses to expire a checkout that is already over.
		retrieve := &stripe.CheckoutSessionRetrieveParams{}
		onAccount(&retrieve.Params, accountID)
		session, err = p.client.V1CheckoutSessions.Retrieve(ctx, sessionID, retrieve)
		if err != nil {
			return checkoutOutcome{}, stripeChargeError(accountID, err)
		}
	}
	switch session.Status {
	case stripe.CheckoutSessionStatusComplete:
		return checkoutOutcome{Session: *session, Paid: true}, nil
	case stripe.CheckoutSessionStatusExpired:
		return checkoutOutcome{Session: *session}, nil
	default:
		return checkoutOutcome{}, fmt.Errorf("checkout is still open")
	}
}

func (p *stripePaymentProvider) CheckoutForPayment(ctx context.Context, accountID, paymentID string) (string, error) {
	if p == nil || p.client == nil {
		return "", fmt.Errorf("stripe provider unavailable")
	}
	params := &stripe.CheckoutSessionListParams{PaymentIntent: stripe.String(paymentID)}
	if accountID != "" {
		params.SetStripeAccount(accountID)
	}
	for session, err := range p.client.V1CheckoutSessions.List(ctx, params).All(ctx) {
		if err != nil {
			return "", err
		}
		return session.ID, nil
	}
	return "", nil
}

func (a *App) handleStripeWebhook(w http.ResponseWriter, r *http.Request) {
	event, ok := a.readStripeNotice(w, r, a.config.StripeWebhookSecret)
	if !ok {
		return
	}
	// Organizers' accounts have their own endpoint and signing secret.
	if event.Account != "" {
		w.WriteHeader(http.StatusOK)
		return
	}
	if err := a.processStripeWebhookEvent(r.Context(), event); err != nil {
		writeError(w, http.StatusInternalServerError, "could not process webhook")
		return
	}
	w.WriteHeader(http.StatusOK)
}

// readStripeNotice returns a notice signed with secret, or answers the request.
func (a *App) readStripeNotice(w http.ResponseWriter, r *http.Request, secret string) (stripe.Event, bool) {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		writeError(w, http.StatusServiceUnavailable, "webhook secret unavailable")
		return stripe.Event{}, false
	}

	payload, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "webhook payload too large")
			return stripe.Event{}, false
		}
		writeError(w, http.StatusBadRequest, "invalid webhook payload")
		return stripe.Event{}, false
	}

	// Events carry the Stripe account's API version, which moves ahead of this
	// library's. The signature is still checked, and the few fields read below are
	// compared with our own records before a ticket counts as paid.
	event, err := webhook.ConstructEventWithOptions(payload, r.Header.Get("Stripe-Signature"), secret,
		webhook.ConstructEventOptions{IgnoreAPIVersionMismatch: true})
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid stripe webhook signature")
		return stripe.Event{}, false
	}
	if a.db == nil {
		writeError(w, http.StatusServiceUnavailable, "database unavailable")
		return stripe.Event{}, false
	}
	return event, true
}

// processStripeWebhookEvent applies a notice once. event.Account says which
// account it is about: "" is the platform's.
func (a *App) processStripeWebhookEvent(ctx context.Context, event stripe.Event) error {
	// A refund or dispute names the payment, not the checkout. Stripe is asked
	// which checkout took it before any row is locked.
	var change paymentChange
	paymentChanged := isPaymentChange(event.Type)
	if paymentChanged {
		var err error
		if change, err = a.readPaymentChange(ctx, event); err != nil {
			return err
		}
	}
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	inserted, err := a.recordStripeWebhookEvent(ctx, tx, string(event.Type), event.ID)
	if err != nil || !inserted {
		return err
	}

	switch {
	case event.Type == stripe.EventTypeCheckoutSessionCompleted:
		if err := a.fulfillCheckoutSessionCompleted(ctx, tx, event); err != nil {
			return err
		}
	case event.Type == stripe.EventTypeCheckoutSessionExpired:
		if err := a.expireCheckoutSession(ctx, tx, event); err != nil {
			return err
		}
	case paymentChanged:
		if err := a.applyPaymentChange(ctx, tx, event.ID, change); err != nil {
			return err
		}
	default:
		// ignored event types are acknowledged after recording idempotency
	}

	return tx.Commit(ctx)
}

func (a *App) recordStripeWebhookEvent(ctx context.Context, tx pgx.Tx, eventType string, eventID string) (bool, error) {
	var insertedID string
	err := tx.QueryRow(ctx, `
		insert into payment_webhook_events (id, provider, event_type)
		values ($1, 'stripe', $2)
		on conflict do nothing
		returning id
	`, eventID, eventType).Scan(&insertedID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (a *App) fulfillCheckoutSessionCompleted(ctx context.Context, tx pgx.Tx, event stripe.Event) error {
	var session stripe.CheckoutSession
	if err := json.Unmarshal(event.Data.Raw, &session); err != nil {
		return err
	}
	var ticket webhookTicketRow
	// problem records a payment this app could not match, with what is known by then.
	problem := func(reason string, attemptID string) error {
		return a.recordPaymentProblem(ctx, tx, event.ID, reason, session, ticket, attemptID)
	}
	ticketID := strings.TrimSpace(session.Metadata["ticket_id"])
	if ticketID == "" || strings.TrimSpace(session.ID) == "" {
		return problem("missing_ticket_or_session", "")
	}
	if _, err := uuid.Parse(ticketID); err != nil {
		return problem("invalid_ticket", "")
	}

	err := tx.QueryRow(ctx, `
		select t.id, t.event_id, t.email, t.code, t.amount_cents, t.currency, e.title, e.starts_at, e.time_zone, e.location_display, t.payment_status, coalesce(t.stripe_checkout_session_id, ''), e.status, t.refund_policy
		from tickets t
		join events e on e.id = t.event_id
		where t.id = $1
		for update
	`, ticketID).Scan(&ticket.ID, &ticket.EventID, &ticket.Email, &ticket.Code, &ticket.AmountCents, &ticket.Currency, &ticket.EventTitle, &ticket.StartsAt, &ticket.TimeZone, &ticket.Location, &ticket.PaymentStatus, &ticket.StripeCheckoutSessionID, &ticket.EventStatus, &ticket.RefundPolicy)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return problem("unknown_ticket", "")
		}
		return err
	}
	attemptID := strings.TrimSpace(session.Metadata["checkout_attempt_id"])
	if attemptID != "" {
		if _, err := uuid.Parse(attemptID); err != nil {
			return problem("invalid_attempt", "")
		}
	}
	if attemptID == "" {
		var hasAttempt bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from payment_checkout_attempts where ticket_id = $1)`, ticket.ID).Scan(&hasAttempt); err != nil {
			return err
		}
		if hasAttempt {
			return problem("missing_attempt", "")
		}
	}
	// The same notice can arrive again after the show closed or the guest was refunded.
	settled := ticket.StripeCheckoutSessionID == session.ID && (ticket.PaymentStatus == "paid" || ticket.PaymentStatus == "refunded")
	// Validate the immutable payment tuple before a recovery callback is allowed
	// to bind an unknown attempt to a provider session.
	if !settled && eventStatusIsClosed(ticket.EventStatus) {
		return problem("event_closed", "")
	}
	if string(session.PaymentStatus) != string(stripe.CheckoutSessionPaymentStatusPaid) {
		return problem("payment_not_paid", "")
	}
	if session.AmountTotal != int64(ticket.AmountCents) {
		return problem("amount_mismatch", "")
	}
	if strings.ToLower(strings.TrimSpace(string(session.Currency))) != strings.ToLower(strings.TrimSpace(ticket.Currency)) {
		return problem("currency_mismatch", "")
	}
	if attemptID != "" {
		var storedTicketID, provider, storedSession, status, storedAccount string
		err = tx.QueryRow(ctx, `
			select ticket_id, provider, coalesce(provider_session_id, ''), status, coalesce(provider_account_id, '')
			from payment_checkout_attempts where id = $1 for update
		`, attemptID).Scan(&storedTicketID, &provider, &storedSession, &status, &storedAccount)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return problem("unknown_attempt", "")
			}
			return err
		}
		if storedTicketID != ticket.ID || provider != "stripe" || storedAccount != event.Account || (storedSession != "" && storedSession != session.ID) || (status != "ready" && status != "unknown" && status != "creating" && status != "fulfilled" && status != "expired") || strings.TrimSpace(session.Metadata["event_id"]) != ticket.EventID {
			return problem("attempt_mismatch", attemptID)
		}
		if storedSession == "" && ticket.PaymentStatus == "cancelled" {
			return problem("paid_after_release", attemptID)
		}
		if storedSession == "" {
			if ticket.StripeCheckoutSessionID != "" && ticket.StripeCheckoutSessionID != session.ID {
				return problem("session_mismatch", attemptID)
			}
			if err := attachCheckoutFromWebhook(ctx, tx, ticket.ID, attemptID, session.ID); err != nil {
				return err
			}
			ticket.StripeCheckoutSessionID = session.ID
		}
	}
	if settled {
		return a.setStripeWebhookOutcomeLink(ctx, tx, event.ID, "ignored", "duplicate_completed", ticket.ID, attemptID)
	}
	if ticket.PaymentStatus == "cancelled" && ticket.StripeCheckoutSessionID == session.ID {
		return problem("paid_after_release", attemptID)
	}
	if ticket.StripeCheckoutSessionID != session.ID || !ticketJourneyIsPaymentPending(ticket.PaymentStatus) {
		return problem("ticket_not_pending", attemptID)
	}

	if err := completeCheckout(ctx, tx, ticket.ID, attemptID, session.ID); err != nil {
		return err
	}
	txCtx := context.WithValue(ctx, txContextKey{}, tx)

	if err := a.audit(txCtx, "", "ticket.payment_completed", "ticket", ticket.ID, map[string]any{
		"eventId":                 session.Metadata["event_id"],
		"stripeEventId":           event.ID,
		"stripeCheckoutSessionId": session.ID,
		"email":                   ticket.Email,
		"amountCents":             ticket.AmountCents,
		"currency":                ticket.Currency,
		"paymentStatus":           "paid",
	}); err != nil {
		return err
	}

	ticketURL := a.publicTicketURL(ticket.Code)
	body := fmt.Sprintf("Your ticket for %s\n\n%sView your ticket: %s", ticket.EventTitle, whenAndWhere(ticket.StartsAt, ticket.TimeZone, ticket.Location), ticketURL)
	switch ticket.EventStatus {
	case eventStatusCancelled:
		body = fmt.Sprintf("%s was cancelled while you were paying. The organizer can see your payment and refund it.\n\nView your ticket: %s", ticket.EventTitle, ticketURL)
	case eventStatusPostponed:
		body = fmt.Sprintf("%s was postponed while you were paying. It has no new date yet. Your ticket will be valid for the new date, or you can ask the organizer for a full refund.\n\nView your ticket: %s", ticket.EventTitle, ticketURL)
	}
	if ticket.RefundPolicy != "" {
		body += "\n\nRefund policy: " + ticket.RefundPolicy
	}
	if _, err := a.enqueueEmail(txCtx, consentPurposeTransactional, outgoingEmail{Recipient: ticket.Email, Subject: "Your ticket for " + ticket.EventTitle, Body: body, RelatedType: "ticket", RelatedID: ticket.ID}); err != nil {
		return err
	}

	return a.setStripeWebhookOutcomeLink(ctx, tx, event.ID, "fulfilled", "", ticket.ID, attemptID)
}

// recordPaymentProblem keeps a payment that could not be matched to a ticket, for
// the event's owner and finance members. The event comes from the ticket. When no
// ticket was found it comes from the metadata this app put on the checkout.
func (a *App) recordPaymentProblem(ctx context.Context, tx pgx.Tx, webhookEventID, reason string, session stripe.CheckoutSession, ticket webhookTicketRow, attemptID string) error {
	eventID := ticket.EventID
	if parsed, err := uuid.Parse(strings.TrimSpace(session.Metadata["event_id"])); eventID == "" && err == nil {
		eventID = parsed.String()
	}
	var received *int64
	if session.PaymentStatus == stripe.CheckoutSessionPaymentStatusPaid {
		received = &session.AmountTotal
	}
	return a.markPaymentProblem(ctx, tx, webhookEventID, reason, ticket.ID, attemptID, eventID, received, string(session.Currency))
}

// markPaymentProblem lists a provider notice under the event's payment problems, and
// emails the people who have to act on it.
// received is what the guest paid, or nil when nothing was paid.
func (a *App) markPaymentProblem(ctx context.Context, tx pgx.Tx, webhookEventID, reason, ticketID, attemptID, eventID string, received *int64, currency string) error {
	if err := a.setStripeWebhookOutcomeLink(ctx, tx, webhookEventID, "anomalous", reason, ticketID, attemptID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		update payment_webhook_events
		set event_id = (select id from events where id = nullif($2, '')::uuid),
		    amount_received_cents = $3,
		    received_currency = case when $3::bigint is null then null else nullif(lower($4), '') end
		where id = $1
	`, webhookEventID, eventID, received, strings.TrimSpace(currency)); err != nil {
		return err
	}
	return a.emailPaymentProblem(ctx, tx, webhookEventID, reason, eventID, received)
}

func (a *App) setStripeWebhookOutcomeLink(ctx context.Context, tx pgx.Tx, eventID, outcome, reason, ticketID, attemptID string) error {
	_, err := tx.Exec(ctx, `
		update payment_webhook_events
		set outcome = $2, outcome_reason = nullif($3, ''),
		    ticket_id = nullif($4, '')::uuid,
		    checkout_attempt_id = nullif($5, '')::uuid
		where id = $1
	`, eventID, outcome, reason, ticketID, attemptID)
	return err
}

func (a *App) expireCheckoutSession(ctx context.Context, tx pgx.Tx, event stripe.Event) error {
	var session stripe.CheckoutSession
	if err := json.Unmarshal(event.Data.Raw, &session); err != nil {
		return err
	}
	var ticket webhookTicketRow
	// problem records a payment this app could not match, with what is known by then.
	problem := func(reason string, attemptID string) error {
		return a.recordPaymentProblem(ctx, tx, event.ID, reason, session, ticket, attemptID)
	}
	ticketID := strings.TrimSpace(session.Metadata["ticket_id"])
	if ticketID == "" || strings.TrimSpace(session.ID) == "" {
		return problem("missing_ticket_or_session", "")
	}
	if _, err := uuid.Parse(ticketID); err != nil {
		return problem("invalid_ticket", "")
	}
	err := tx.QueryRow(ctx, `
		select t.id, t.event_id, t.email, t.code, t.amount_cents, t.currency, e.title, t.payment_status, coalesce(t.stripe_checkout_session_id, ''), e.status
		from tickets t join events e on e.id = t.event_id
		where t.id = $1 for update
	`, ticketID).Scan(&ticket.ID, &ticket.EventID, &ticket.Email, &ticket.Code, &ticket.AmountCents, &ticket.Currency, &ticket.EventTitle, &ticket.PaymentStatus, &ticket.StripeCheckoutSessionID, &ticket.EventStatus)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return problem("unknown_ticket", "")
		}
		return err
	}
	attemptID := strings.TrimSpace(session.Metadata["checkout_attempt_id"])
	if attemptID != "" {
		if _, err := uuid.Parse(attemptID); err != nil {
			return problem("invalid_attempt", "")
		}
		if strings.ToLower(strings.TrimSpace(string(session.Currency))) != strings.ToLower(strings.TrimSpace(ticket.Currency)) || session.AmountTotal != int64(ticket.AmountCents) {
			return problem("payment_tuple_mismatch", "")
		}
	}
	if attemptID == "" {
		var hasAttempt bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from payment_checkout_attempts where ticket_id = $1)`, ticket.ID).Scan(&hasAttempt); err != nil {
			return err
		}
		if hasAttempt {
			return problem("missing_attempt", "")
		}
	} else {
		var storedTicketID, provider, storedSession, status, storedAccount string
		err = tx.QueryRow(ctx, `select ticket_id, provider, coalesce(provider_session_id, ''), status, coalesce(provider_account_id, '') from payment_checkout_attempts where id = $1 for update`, attemptID).Scan(&storedTicketID, &provider, &storedSession, &status, &storedAccount)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return problem("unknown_attempt", "")
			}
			return err
		}
		if storedTicketID != ticket.ID || provider != "stripe" || storedAccount != event.Account || (storedSession != "" && storedSession != session.ID) || (status != "creating" && status != "unknown" && status != "ready" && status != "expired" && status != "fulfilled") || strings.TrimSpace(session.Metadata["event_id"]) != ticket.EventID {
			return problem("attempt_mismatch", attemptID)
		}
	}
	if ticket.PaymentStatus == "paid" && ticket.StripeCheckoutSessionID == session.ID {
		return a.setStripeWebhookOutcomeLink(ctx, tx, event.ID, "ignored", "completed_before_expired", ticket.ID, attemptID)
	}
	if ticket.PaymentStatus == "cancelled" && ticket.StripeCheckoutSessionID == session.ID {
		return a.setStripeWebhookOutcomeLink(ctx, tx, event.ID, "ignored", "duplicate_expired", ticket.ID, attemptID)
	}
	if !ticketJourneyIsPaymentPending(ticket.PaymentStatus) || (ticket.StripeCheckoutSessionID != "" && ticket.StripeCheckoutSessionID != session.ID) {
		return a.setStripeWebhookOutcomeLink(ctx, tx, event.ID, "ignored", "ticket_not_pending", ticket.ID, attemptID)
	}
	if err := cancelCheckout(ctx, tx, ticket.ID, attemptID, session.ID); err != nil {
		return err
	}
	txCtx := context.WithValue(ctx, txContextKey{}, tx)
	if err := a.audit(txCtx, "", "ticket.payment_expired", "ticket", ticket.ID, map[string]any{
		"eventId":                 session.Metadata["event_id"],
		"stripeEventId":           event.ID,
		"stripeCheckoutSessionId": session.ID,
		"paymentStatus":           "cancelled",
	}); err != nil {
		return err
	}
	return a.setStripeWebhookOutcomeLink(ctx, tx, event.ID, "expired", "", ticket.ID, attemptID)
}
