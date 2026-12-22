package app

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stripe/stripe-go/v85"
)

// This file owns the organizer's own account at the payment provider. A
// workspace has at most one. The provider collects identity and bank details on
// its own pages; this app keeps only the account's ID and whether it can take
// payments. See docs/adr/0009-organizers-own-stripe-accounts.md.

type paymentAccountStatus string

const (
	// The provider is waiting for the organizer to fill something in.
	accountNeedsDetails paymentAccountStatus = "needs_details"
	// The provider is checking what the organizer entered.
	accountChecking paymentAccountStatus = "checking"
	// The account can take card payments.
	accountReady paymentAccountStatus = "ready"
	// The provider will not turn on card payments. Only the provider can say why.
	accountBlocked paymentAccountStatus = "blocked"
	// The account was closed, or its owner disconnected it from this app.
	accountDisconnected paymentAccountStatus = "disconnected"
)

var (
	// errAccountGone means the provider no longer lets this app use the account.
	errAccountGone = errors.New("payment account is closed or disconnected")
	// errAccountRefused means the provider will not open an account as asked.
	errAccountRefused = errors.New("payment account was refused")
)

// paymentAccountRequest opens an organizer's account. Two requests with the same
// key must be identical, and give the same account.
type paymentAccountRequest struct {
	IdempotencyKey string
	DisplayName    string
	// Country is an upper-case ISO 3166 code. The provider needs it at the start
	// and does not let it change.
	Country string
}

type paymentAccountDTO struct {
	// Available is false on a server that cannot connect accounts.
	Available bool   `json:"available"`
	Status    string `json:"status" enum:"none,needs_details,checking,ready,blocked,disconnected"`
	// AccountID is the provider's name for the account, null until there is one.
	AccountID *string `json:"accountId"`
	Country   *string `json:"country"`
	CheckedAt *string `json:"checkedAt"`
	// CountryFixed is true once the account has been ready: from then on it can
	// only be replaced after it is disconnected.
	CountryFixed bool `json:"countryFixed"`
	// SalesStopped is true when the workspace sold on an account of its own and has
	// none now that can take payments.
	SalesStopped bool `json:"salesStopped"`
}

type paymentAccountSetupRequest struct {
	Country string `json:"country"`
}

type paymentAccountSetupDTO struct {
	// URL is a page at the provider. It works once and for a few minutes.
	URL string `json:"url"`
}

type paymentAccountRow struct {
	IdempotencyKey string
	DisplayName    string
	Country        string
	AccountID      string
	Status         paymentAccountStatus
	CheckedAt      *time.Time
	FirstReadyAt   *time.Time
}

// canSell reports whether new tickets can be charged on the account.
func (row *paymentAccountRow) canSell() bool {
	return row != nil && row.AccountID != "" && row.Status == accountReady
}

// wasReady reports whether the account has ever been able to take payments.
func (row *paymentAccountRow) wasReady() bool { return row != nil && row.FirstReadyAt != nil }

// sellsOnOwnAccount reports whether the workspace has ever had an account of its
// own that could take payments. It stays true when that account is replaced.
func sellsOnOwnAccount(ctx context.Context, q queryRower, workspaceID string) (bool, error) {
	var own bool
	err := q.QueryRow(ctx, `select sells_on_own_account from workspaces where id = $1`, workspaceID).Scan(&own)
	return own, err
}

var countryPattern = regexp.MustCompile(`^[A-Z]{2}$`)

// canConnectPaymentAccounts reports whether organizers can connect an account
// here. Without the signing secret for their accounts' notices this app would
// not hear about payments, refunds or problems on them.
func (a *App) canConnectPaymentAccounts() bool {
	return a.payments != nil && strings.TrimSpace(a.config.StripeConnectWebhookSecret) != "" && strings.TrimSpace(a.config.PublicWebURL) != ""
}

func loadPaymentAccount(ctx context.Context, q queryRower, workspaceID string, lock bool) (*paymentAccountRow, error) {
	query := `
		select provider_idempotency_key, display_name, country, coalesce(provider_account_id, ''), status, checked_at, first_ready_at
		from workspace_payment_accounts where workspace_id = $1`
	if lock {
		query += ` for update`
	}
	var row paymentAccountRow
	err := q.QueryRow(ctx, query, workspaceID).Scan(&row.IdempotencyKey, &row.DisplayName, &row.Country, &row.AccountID, &row.Status, &row.CheckedAt, &row.FirstReadyAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (a *App) paymentAccountDTO(row *paymentAccountRow, ownAccount bool) paymentAccountDTO {
	dto := paymentAccountDTO{Available: a.canConnectPaymentAccounts(), Status: "none", SalesStopped: ownAccount && !row.canSell()}
	if row == nil {
		return dto
	}
	dto.Country = &row.Country
	dto.CountryFixed = row.wasReady() && row.Status != accountDisconnected
	if row.AccountID == "" {
		return dto
	}
	dto.Status, dto.AccountID = string(row.Status), &row.AccountID
	if row.CheckedAt != nil {
		checkedAt := row.CheckedAt.UTC().Format(time.RFC3339)
		dto.CheckedAt = &checkedAt
	}
	return dto
}

func (a *App) handleGetPaymentAccount(w http.ResponseWriter, r *http.Request) {
	a.writePaymentAccount(w, r, false)
}

// handleCheckPaymentAccount asks the provider for the account's state now, for
// someone who has just come back from the provider's pages.
func (a *App) handleCheckPaymentAccount(w http.ResponseWriter, r *http.Request) {
	a.writePaymentAccount(w, r, true)
}

func (a *App) writePaymentAccount(w http.ResponseWriter, r *http.Request, ask bool) {
	w.Header().Set("Cache-Control", "no-store")
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	workspaceID := r.PathValue("workspaceID")
	if _, ok := a.requirePermission(r, workspaceID, permFinance); !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	row, err := loadPaymentAccount(r.Context(), a.db, workspaceID, false)
	if err == nil && ask && row != nil && row.AccountID != "" {
		if !a.canConnectPaymentAccounts() {
			writeError(w, http.StatusServiceUnavailable, "connecting a Stripe account is not turned on here")
			return
		}
		if err := a.checkPaymentAccount(r.Context(), row.AccountID); err != nil {
			writeError(w, http.StatusBadGateway, "Stripe did not answer. Try again in a minute.")
			return
		}
		row, err = loadPaymentAccount(r.Context(), a.db, workspaceID, false)
	}
	var ownAccount bool
	if err == nil {
		ownAccount, err = sellsOnOwnAccount(r.Context(), a.db, workspaceID)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load the Stripe account")
		return
	}
	writeJSON(w, http.StatusOK, a.paymentAccountDTO(row, ownAccount))
}

// handleSetUpPaymentAccount opens the workspace's account if it has none, and
// answers with a page at the provider where its owner enters their details.
func (a *App) handleSetUpPaymentAccount(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	var req paymentAccountSetupRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	country := strings.ToUpper(strings.TrimSpace(req.Country))
	if country != "" && !countryPattern.MatchString(country) {
		writeError(w, http.StatusBadRequest, "choose a country")
		return
	}
	workspaceID := r.PathValue("workspaceID")
	var row *paymentAccountRow
	var actorID string
	if err := a.runOperatorCommand(r, permConnectPayments, inWorkspace(workspaceID), func(tx pgx.Tx, actor string) (err error) {
		if !a.canConnectPaymentAccounts() {
			return refuse(http.StatusServiceUnavailable, "connecting a Stripe account is not turned on here")
		}
		actorID = actor
		row, err = preparePaymentAccount(r.Context(), tx, workspaceID, actor, country)
		return err
	}); err != nil {
		writeCommandError(w, err, "could not start Stripe setup")
		return
	}

	if row.AccountID == "" {
		if err := a.openPaymentAccount(r.Context(), workspaceID, actorID, row); err != nil {
			if errors.Is(err, errAccountRefused) {
				writeError(w, http.StatusConflict, "Stripe did not accept that country. Choose another one.")
				return
			}
			writeError(w, http.StatusBadGateway, "Stripe did not answer. Try again in a minute.")
			return
		}
	}
	link, err := a.payments.AccountSetupURL(r.Context(), row.AccountID, a.paymentAccountReturnURL(workspaceID, "back"), a.paymentAccountReturnURL(workspaceID, "expired"))
	if errors.Is(err, errAccountGone) {
		if err := a.checkPaymentAccount(r.Context(), row.AccountID); err != nil {
			writeError(w, http.StatusBadGateway, "Stripe did not answer. Try again in a minute.")
			return
		}
		writeError(w, http.StatusConflict, "This Stripe account is closed or no longer connected. Connect another one.")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadGateway, "Stripe did not answer. Try again in a minute.")
		return
	}
	writeJSON(w, http.StatusOK, paymentAccountSetupDTO{URL: link})
}

func (a *App) paymentAccountReturnURL(workspaceID, outcome string) string {
	query := url.Values{"workspaceId": {workspaceID}, "stripe": {outcome}}
	return strings.TrimRight(strings.TrimSpace(a.config.PublicWebURL), "/") + "/workspace?" + query.Encode()
}

// preparePaymentAccount returns the workspace's account, or records the request
// that will open one. It commits before the provider is called, so a second tab
// or a retry sends the same request. A disconnected account is replaced, and so
// is one opened for the wrong country that was never ready.
func preparePaymentAccount(ctx context.Context, tx pgx.Tx, workspaceID, actorID, country string) (*paymentAccountRow, error) {
	var displayName string
	// The workspace's lock makes two first requests wait for each other.
	if err := tx.QueryRow(ctx, `select name from workspaces where id = $1 for no key update`, workspaceID).Scan(&displayName); err != nil {
		return nil, err
	}
	row, err := loadPaymentAccount(ctx, tx, workspaceID, true)
	if err != nil {
		return nil, err
	}
	wrongCountry := row != nil && country != "" && country != row.Country
	if row != nil && row.Status != accountDisconnected && (!wrongCountry || row.wasReady()) {
		return row, nil
	}
	if country == "" {
		return nil, refuse(http.StatusBadRequest, "choose a country")
	}
	row = &paymentAccountRow{IdempotencyKey: "workspace-account-" + uuid.NewString(), DisplayName: displayName, Country: country, Status: accountNeedsDetails}
	if _, err := tx.Exec(ctx, `delete from workspace_payment_accounts where workspace_id = $1`, workspaceID); err != nil {
		return nil, err
	}
	_, err = tx.Exec(ctx, `
		insert into workspace_payment_accounts (workspace_id, provider_idempotency_key, display_name, country, created_by_person_id)
		values ($1, $2, $3, $4, $5)
	`, workspaceID, row.IdempotencyKey, row.DisplayName, row.Country, actorID)
	return row, err
}

// openPaymentAccount asks the provider for the account that row describes and
// stores its ID. After an unclear answer the request stays, to be repeated.
func (a *App) openPaymentAccount(ctx context.Context, workspaceID, actorID string, row *paymentAccountRow) error {
	accountID, err := a.payments.CreateAccount(ctx, paymentAccountRequest{IdempotencyKey: row.IdempotencyKey, DisplayName: row.DisplayName, Country: row.Country})
	if errors.Is(err, errAccountRefused) {
		if _, deleteErr := a.db.Exec(ctx, `
			delete from workspace_payment_accounts
			where workspace_id = $1 and provider_idempotency_key = $2 and provider_account_id is null
		`, workspaceID, row.IdempotencyKey); deleteErr != nil {
			return deleteErr
		}
		return err
	}
	if err != nil {
		return err
	}
	if strings.TrimSpace(accountID) == "" {
		return errors.New("provider returned no account")
	}
	// The browser may have gone; the account exists either way.
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	err = pgx.BeginFunc(saveCtx, a.db, func(tx pgx.Tx) error {
		saved, err := tx.Exec(saveCtx, `
			update workspace_payment_accounts set provider_account_id = $3
			where workspace_id = $1 and provider_idempotency_key = $2 and provider_account_id is null
		`, workspaceID, row.IdempotencyKey, accountID)
		if err != nil || saved.RowsAffected() == 0 {
			// Another tab stored the same account first.
			return err
		}
		return auditTx(saveCtx, tx, actorID, "workspace.payment_account_opened", "workspace", workspaceID, map[string]any{
			"providerAccountId": accountID, "country": row.Country,
		})
	})
	row.AccountID = accountID
	return err
}

// checkPaymentAccount asks the provider for an account's state and stores it.
func (a *App) checkPaymentAccount(ctx context.Context, accountID string) error {
	askedAt := time.Now()
	status, err := a.payments.AccountStatus(ctx, accountID)
	if errors.Is(err, errAccountGone) {
		status, err = accountDisconnected, nil
	}
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, a.db, func(tx pgx.Tx) error {
		if status == accountReady {
			// Before the account's row, in the same order as preparePaymentAccount.
			if _, err := tx.Exec(ctx, `
				update workspaces set sells_on_own_account = true
				where id = (select workspace_id from workspace_payment_accounts where provider_account_id = $1) and not sells_on_own_account
			`, accountID); err != nil {
				return err
			}
		}
		var workspaceID string
		var before paymentAccountStatus
		err := tx.QueryRow(ctx, `
			select workspace_id, status from workspace_payment_accounts
			where provider_account_id = $1 and (checked_at is null or checked_at <= $2)
			for update
		`, accountID, askedAt).Scan(&workspaceID, &before)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // Replaced, or a later answer is already stored.
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			update workspace_payment_accounts
			set status = $2, checked_at = $3,
			    first_ready_at = case when $2 = 'ready' then coalesce(first_ready_at, $3) else first_ready_at end
			where workspace_id = $1
		`, workspaceID, string(status), askedAt); err != nil {
			return err
		}
		if status == before {
			return nil
		}
		return auditTx(ctx, tx, "", "workspace.payment_account_status_changed", "workspace", workspaceID, map[string]any{
			"providerAccountId": accountID, "from": string(before), "to": string(status),
		})
	})
}

// handleConnectedAccountWebhook receives notices about organizers' accounts. A
// notice only says that something changed: the account's state is always read
// back from the provider.
func (a *App) handleConnectedAccountWebhook(w http.ResponseWriter, r *http.Request) {
	event, ok := a.readStripeNotice(w, r, a.config.StripeConnectWebhookSecret)
	if !ok {
		return
	}
	if strings.TrimSpace(event.Account) == "" {
		writeError(w, http.StatusBadRequest, "notice names no connected account")
		return
	}
	// A live platform also receives its organizers' test notices.
	if event.Livemode == a.config.stripeLiveMode() {
		if err := a.processConnectedAccountNotice(r.Context(), event); err != nil {
			log.Printf("connected account notice %s was not processed", event.ID)
			writeError(w, http.StatusInternalServerError, "could not process webhook")
			return
		}
	}
	w.WriteHeader(http.StatusOK)
}

func (a *App) processConnectedAccountNotice(ctx context.Context, event stripe.Event) error {
	switch event.Type {
	case stripe.EventTypeAccountUpdated, stripe.EventTypeAccountApplicationDeauthorized:
		var known bool
		if err := a.db.QueryRow(ctx, `select exists (select 1 from workspace_payment_accounts where provider_account_id = $1)`, event.Account).Scan(&known); err != nil || !known {
			return err
		}
		if a.payments == nil {
			return errors.New("payment provider unavailable")
		}
		return a.checkPaymentAccount(ctx, event.Account)
	case stripe.EventTypeCheckoutSessionCompleted, stripe.EventTypeCheckoutSessionExpired:
		if ours, err := a.startedCheckout(ctx, event); err != nil || !ours {
			return err
		}
		return a.processStripeWebhookEvent(ctx, event)
	case stripe.EventTypeChargeRefunded, stripe.EventTypeRefundUpdated, stripe.EventTypeRefundFailed, stripe.EventTypeChargeDisputeCreated:
		var known bool
		if err := a.db.QueryRow(ctx, `select exists (select 1 from payment_checkout_attempts where provider_account_id = $1)`, event.Account).Scan(&known); err != nil || !known {
			return err
		}
		return a.processStripeWebhookEvent(ctx, event)
	default:
		return nil
	}
}

// startedCheckout reports whether this app started the checkout that a notice is
// about, for that ticket and on the account the notice came from. Organizers can
// create checkouts in their own accounts with any metadata they like, so without
// this a notice could name another workspace's ticket.
func (a *App) startedCheckout(ctx context.Context, event stripe.Event) (bool, error) {
	var session stripe.CheckoutSession
	if err := json.Unmarshal(event.Data.Raw, &session); err != nil {
		return false, err
	}
	attemptID, attemptErr := uuid.Parse(strings.TrimSpace(session.Metadata["checkout_attempt_id"]))
	ticketID, ticketErr := uuid.Parse(strings.TrimSpace(session.Metadata["ticket_id"]))
	if attemptErr != nil || ticketErr != nil {
		return false, nil
	}
	var started bool
	err := a.db.QueryRow(ctx, `
		select exists (
			select 1 from payment_checkout_attempts
			where id = $1 and ticket_id = $2 and provider_account_id = $3
			  and (provider_session_id is null or provider_session_id = $4)
		)
	`, attemptID, ticketID, event.Account, session.ID).Scan(&started)
	return started, err
}
