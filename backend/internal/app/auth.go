package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

const (
	authCookieName         = "subcult_access"
	refreshCookieName      = "subcult_refresh"
	authTokenHeader        = "X-Subcult-Access-Token"
	refreshTokenHeader     = "X-Subcult-Refresh-Token"
	accessTokenLifetime    = 15 * time.Minute
	refreshTokenLifetime   = 30 * 24 * time.Hour
	verificationLifetime   = 30 * time.Minute
	recoveryLifetime       = 30 * time.Minute
	identityEmailInterval  = time.Minute
	maxIdentityEmails      = 5
	passwordScheme         = "bcrypt"
	sessionTokenBytes      = 32
	bcryptCost             = 12
	maxPasswordBytes       = 72 // bcrypt reads no further
	maxEmailBytes          = 254
	maxDisplayNameBytes    = 200
	identityVerifyPurpose  = "verify_email"
	identityRecoverPurpose = "recover_password"
)

var errInvalidSession = errors.New("invalid session")

type signupRequest struct {
	Email string `json:"email"`
}

// The name and the password come with the link from the email, because only then is it
// known that they are from the person who reads that address.
type verifyEmailRequest struct {
	Token       string  `json:"token"`
	Password    string  `json:"password"`
	DisplayName *string `json:"displayName"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type recoveryCompleteRequest struct {
	Token       string `json:"token"`
	NewPassword string `json:"newPassword"`
}

type emailRequest struct {
	Email string `json:"email"`
}

type signupResultDTO struct {
	VerificationRequired bool   `json:"verificationRequired"`
	Email                string `json:"email"`
}

type personRow struct {
	ID              string
	DisplayName     sql.NullString
	PasswordHash    string
	EmailCiphertext []byte
	VerifiedAt      sql.NullTime
}

type userRow struct {
	ID          string
	Email       string
	DisplayName sql.NullString
}

type workspaceSummaryRow struct {
	ID   string
	Name string
	Role string
}

type CurrentUserDTO struct {
	ID          string                `json:"id"`
	Email       string                `json:"email"`
	DisplayName *string               `json:"displayName"`
	Workspaces  []WorkspaceSummaryDTO `json:"workspaces"`
	// Invitations are to workspaces this person can join.
	Invitations []pendingInvitationDTO `json:"invitations"`
}

type WorkspaceSummaryDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role" enum:"owner,organizer,finance,door,crew,member,participant"`
}

type sessionTokens struct {
	AccessToken      string
	RefreshToken     string
	AccessExpiresAt  time.Time
	RefreshExpiresAt time.Time
}

type identityQueryer interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

// handleSignup sends a link to the address. Asking again for an account that nobody has
// finished sends another one.
func (a *App) handleSignup(w http.ResponseWriter, r *http.Request) {
	if !a.identityAvailable(w) {
		return
	}
	var req signupRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	email := normalizeEmail(req.Email)
	if !validEmail(email) {
		writeError(w, http.StatusBadRequest, "enter a valid email address")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not start transaction")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	var personID, identityID string
	var verified bool
	err = tx.QueryRow(r.Context(), `
		select person_id, id, verified_at is not null
		from email_identities
		where email_lookup_hash = any($1)
		for update
	`, a.identity.emailLookupHashCandidates(email)).Scan(&personID, &identityID, &verified)
	send := true
	if errors.Is(err, pgx.ErrNoRows) {
		personID, identityID, err = a.createPerson(r.Context(), tx, email)
	} else if err == nil && !verified {
		send = identityEmailAllowed(r.Context(), tx, identityID, identityVerifyPurpose, verificationLifetime)
	}
	if verified || isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "account already exists")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create account")
		return
	}
	if send {
		if err := a.createIdentityChallenge(r.Context(), tx, personID, identityID, email, identityVerifyPurpose, verificationLifetime); err != nil {
			writeError(w, http.StatusInternalServerError, "could not create verification")
			return
		}
	}
	if err := a.recordAuthEvent(r.Context(), tx, personID, "", "signup_requested"); err != nil {
		writeError(w, http.StatusInternalServerError, "could not record authentication event")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save account")
		return
	}
	writeJSON(w, http.StatusAccepted, signupResultDTO{VerificationRequired: true, Email: email})
}

// createPerson adds an account that nobody can sign in to yet: it has no password, and
// verifyPassword refuses every password for an empty hash.
func (a *App) createPerson(ctx context.Context, tx pgx.Tx, email string) (personID, identityID string, err error) {
	ciphertext, lookupHash, err := a.identity.protectEmail(email)
	if err != nil {
		return "", "", err
	}
	if err := tx.QueryRow(ctx, `insert into people (email, password_hash) values ($1, '') returning id`, email).Scan(&personID); err != nil {
		return "", "", err
	}
	err = tx.QueryRow(ctx, `
		insert into email_identities (person_id, email_ciphertext, email_lookup_hash)
		values ($1, $2, $3)
		returning id
	`, personID, ciphertext, lookupHash).Scan(&identityID)
	return personID, identityID, err
}

func (a *App) handleVerifyEmail(w http.ResponseWriter, r *http.Request) {
	if !a.identityAvailable(w) {
		return
	}
	var req verifyEmailRequest
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Token) == "" {
		writeError(w, http.StatusBadRequest, "token is required")
		return
	}
	displayName := normalizeDisplayName(req.DisplayName)
	if problem := passwordProblem(req.Password); problem != "" {
		writeError(w, http.StatusBadRequest, problem)
		return
	}
	if displayName != nil && len(*displayName) > maxDisplayNameBytes {
		writeError(w, http.StatusBadRequest, "name is too long")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not start transaction")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	personID, identityID, err := consumeIdentityChallenge(r.Context(), tx, req.Token, identityVerifyPurpose)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid or expired verification")
		return
	}
	verified, err := tx.Exec(r.Context(), `
		update email_identities
		set verified_at = now(), updated_at = now()
		where id = $1 and verified_at is null
	`, identityID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not verify email")
		return
	}
	if verified.RowsAffected() != 1 {
		writeError(w, http.StatusUnauthorized, "invalid or expired verification")
		return
	}
	// Hashing is slow, so it waits until the link has proved good.
	passwordHash, err := hashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not hash password")
		return
	}
	if _, err := tx.Exec(r.Context(), `update people set password_hash = $2, display_name = $3 where id = $1`, personID, passwordHash, displayName); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save account")
		return
	}
	tokens, familyID, err := issueSession(r.Context(), tx, personID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create session")
		return
	}
	if err := a.recordAuthEvent(r.Context(), tx, personID, familyID, "email_verified"); err != nil {
		writeError(w, http.StatusInternalServerError, "could not record authentication event")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save verification")
		return
	}
	a.setSession(w, r, tokens)
	user, err := a.loadCurrentUser(r.Context(), personID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load current user")
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (a *App) handleRequestVerification(w http.ResponseWriter, r *http.Request) {
	if !a.identityAvailable(w) {
		return
	}
	var req emailRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	lookupHashes := a.identity.emailLookupHashCandidates(req.Email)
	var personID, identityID string
	var ciphertext []byte
	var verifiedAt sql.NullTime
	err := a.db.QueryRow(r.Context(), `
		select person_id, id, email_ciphertext, verified_at
		from email_identities
		where email_lookup_hash = any($1)
	`, lookupHashes).Scan(&personID, &identityID, &ciphertext, &verifiedAt)
	if err == nil && !verifiedAt.Valid {
		email, revealErr := a.identity.revealEmail(ciphertext)
		if revealErr == nil {
			tx, beginErr := a.db.Begin(r.Context())
			if beginErr == nil {
				defer func() { _ = tx.Rollback(r.Context()) }()
				if identityEmailAllowed(r.Context(), tx, identityID, identityVerifyPurpose, verificationLifetime) {
					if challengeErr := a.createIdentityChallenge(r.Context(), tx, personID, identityID, email, identityVerifyPurpose, verificationLifetime); challengeErr == nil {
						_ = tx.Commit(r.Context())
					}
				}
			}
		}
	}
	writeJSON(w, http.StatusAccepted, map[string]bool{"ok": true})
}

func (a *App) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !a.identityAvailable(w) {
		return
	}
	var req loginRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	email := normalizeEmail(req.Email)
	// The limiter keeps the address, so it must not be one that no account can have.
	if email == "" || len(email) > maxEmailBytes || req.Password == "" {
		writeError(w, http.StatusBadRequest, "invalid email or password")
		return
	}
	address := clientAddress(r)
	if retryAfter := a.logins.start(email, address); retryAfter > 0 {
		w.Header().Set("Retry-After", fmt.Sprintf("%.0f", math.Ceil(retryAfter.Seconds())))
		writeError(w, http.StatusTooManyRequests, "too many login attempts")
		return
	}

	var person personRow
	err := a.db.QueryRow(r.Context(), `
		select p.id, p.display_name, p.password_hash, ei.email_ciphertext, ei.verified_at
		from email_identities ei
		join people p on p.id = ei.person_id
		where ei.email_lookup_hash = any($1)
	`, a.identity.emailLookupHashCandidates(email)).Scan(&person.ID, &person.DisplayName, &person.PasswordHash, &person.EmailCiphertext, &person.VerifiedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		_ = a.recordAuthEvent(r.Context(), a.db, "", "", "login_failed")
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if err != nil {
		a.logins.undo(email, address)
		writeError(w, http.StatusInternalServerError, "could not load account")
		return
	}
	validPassword, upgradedHash := verifyPassword(req.Password, person.PasswordHash)
	if !validPassword {
		_ = a.recordAuthEvent(r.Context(), a.db, person.ID, "", "login_failed")
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if !person.VerifiedAt.Valid {
		a.logins.undo(email, address)
		writeError(w, http.StatusForbidden, "email verification required")
		return
	}
	a.logins.succeed(email, address)
	if upgradedHash != "" {
		_, _ = a.db.Exec(r.Context(), `update people set password_hash = $2 where id = $1`, person.ID, upgradedHash)
	}
	tokens, familyID, err := issueSession(r.Context(), a.db, person.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create session")
		return
	}
	_ = a.recordAuthEvent(r.Context(), a.db, person.ID, familyID, "login_succeeded")
	a.setSession(w, r, tokens)
	user, err := a.loadCurrentUser(r.Context(), person.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load current user")
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (a *App) handleRefreshSession(w http.ResponseWriter, r *http.Request) {
	if !a.identityAvailable(w) {
		return
	}
	refreshToken := refreshTokenFromRequest(r)
	if refreshToken == "" {
		a.clearSession(w)
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	tokens, err := a.rotateSession(r.Context(), refreshToken)
	if err != nil && !errors.Is(err, errInvalidSession) {
		// The token may still be good, so leave the client's session alone.
		writeError(w, http.StatusServiceUnavailable, "could not refresh session")
		return
	}
	if err != nil {
		a.clearSession(w)
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	a.setSession(w, r, tokens)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleLogout(w http.ResponseWriter, r *http.Request) {
	if a.db != nil {
		accessToken := sessionTokenFromRequest(r)
		refreshToken := refreshTokenFromRequest(r)
		_, _ = a.db.Exec(r.Context(), `
			update identity_sessions
			set revoked_at = coalesce(revoked_at, now())
			where family_id in (
				select family_id from identity_sessions
				where access_token_hash = $1 or refresh_token_hash = $2
			)
		`, tokenHash(accessToken), tokenHash(refreshToken))
	}
	a.clearSession(w)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleLogoutAll(w http.ResponseWriter, r *http.Request) {
	personID, ok := a.requirePersonID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if _, err := a.db.Exec(r.Context(), `
		update identity_sessions
		set revoked_at = coalesce(revoked_at, now())
		where person_id = $1 and revoked_at is null
	`, personID); err != nil {
		writeError(w, http.StatusInternalServerError, "could not revoke sessions")
		return
	}
	_ = a.recordAuthEvent(r.Context(), a.db, personID, "", "all_sessions_revoked")
	a.clearSession(w)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleRequestRecovery(w http.ResponseWriter, r *http.Request) {
	if !a.identityAvailable(w) {
		return
	}
	var req emailRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	var personID, identityID string
	var ciphertext []byte
	var verifiedAt sql.NullTime
	err := a.db.QueryRow(r.Context(), `
		select person_id, id, email_ciphertext, verified_at
		from email_identities
		where email_lookup_hash = any($1)
	`, a.identity.emailLookupHashCandidates(req.Email)).Scan(&personID, &identityID, &ciphertext, &verifiedAt)
	if err == nil && verifiedAt.Valid {
		email, revealErr := a.identity.revealEmail(ciphertext)
		if revealErr == nil {
			tx, beginErr := a.db.Begin(r.Context())
			if beginErr == nil {
				defer func() { _ = tx.Rollback(r.Context()) }()
				if identityEmailAllowed(r.Context(), tx, identityID, identityRecoverPurpose, recoveryLifetime) {
					if challengeErr := a.createIdentityChallenge(r.Context(), tx, personID, identityID, email, identityRecoverPurpose, recoveryLifetime); challengeErr == nil {
						_ = a.recordAuthEvent(r.Context(), tx, personID, "", "recovery_requested")
						_ = tx.Commit(r.Context())
					}
				}
			}
		}
	}
	writeJSON(w, http.StatusAccepted, map[string]bool{"ok": true})
}

func (a *App) handleCompleteRecovery(w http.ResponseWriter, r *http.Request) {
	if !a.identityAvailable(w) {
		return
	}
	var req recoveryCompleteRequest
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Token) == "" {
		writeError(w, http.StatusBadRequest, "token is required")
		return
	}
	if problem := passwordProblem(req.NewPassword); problem != "" {
		writeError(w, http.StatusBadRequest, problem)
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not start transaction")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()
	personID, identityID, err := consumeIdentityChallenge(r.Context(), tx, req.Token, identityRecoverPurpose)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid or expired recovery")
		return
	}
	// Hashing is slow, so it waits until the link has proved good.
	passwordHash, err := hashPassword(req.NewPassword)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not hash password")
		return
	}
	var ciphertext []byte
	if err := tx.QueryRow(r.Context(), `select email_ciphertext from email_identities where id = $1`, identityID).Scan(&ciphertext); err != nil {
		writeError(w, http.StatusInternalServerError, "could not load account")
		return
	}
	if _, err := tx.Exec(r.Context(), `update people set password_hash = $2 where id = $1`, personID, passwordHash); err != nil {
		writeError(w, http.StatusInternalServerError, "could not update password")
		return
	}
	if _, err := tx.Exec(r.Context(), `
		update identity_sessions set revoked_at = coalesce(revoked_at, now())
		where person_id = $1 and revoked_at is null
	`, personID); err != nil {
		writeError(w, http.StatusInternalServerError, "could not revoke sessions")
		return
	}
	if err := a.recordAuthEvent(r.Context(), tx, personID, "", "password_recovered"); err != nil {
		writeError(w, http.StatusInternalServerError, "could not record authentication event")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save password")
		return
	}
	if email, err := a.identity.revealEmail(ciphertext); err == nil {
		a.logins.trust(normalizeEmail(email), clientAddress(r))
	}
	a.clearSession(w)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleMe(w http.ResponseWriter, r *http.Request) {
	personID, ok := a.requirePersonID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	user, err := a.loadCurrentUser(r.Context(), personID)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	writeJSON(w, http.StatusOK, user)
}

type mobileAuthDebugDTO struct {
	HasAccessToken  bool   `json:"hasAccessToken"`
	HasRefreshToken bool   `json:"hasRefreshToken"`
	Recognized      bool   `json:"recognized"`
	PersonID        string `json:"personId"`
}

func (a *App) handleMobileAuthDebug(w http.ResponseWriter, r *http.Request) {
	accessToken := sessionTokenFromRequest(r)
	refreshToken := refreshTokenFromRequest(r)
	personID, recognized := a.requirePersonID(r)
	writeJSON(w, http.StatusOK, mobileAuthDebugDTO{HasAccessToken: accessToken != "", HasRefreshToken: refreshToken != "", Recognized: recognized, PersonID: personID})
}

func (a *App) requirePersonID(r *http.Request) (string, bool) {
	if person, ok := r.Context().Value(operatorPersonKey{}).(string); ok && person != "" {
		return person, true
	}
	if a.db == nil {
		return "", false
	}
	token := sessionTokenFromRequest(r)
	if token == "" {
		return "", false
	}
	var personID string
	err := a.db.QueryRow(r.Context(), `
		select person_id
		from identity_sessions
		where access_token_hash = $1
		  and access_expires_at > now()
		  and rotated_at is null
		  and revoked_at is null
	`, tokenHash(token)).Scan(&personID)
	if err != nil {
		return "", false
	}
	_, _ = a.db.Exec(r.Context(), `
		update identity_sessions set last_seen_at = now()
		where access_token_hash = $1
	`, tokenHash(token))
	return personID, true
}

func (a *App) identityAvailable(w http.ResponseWriter) bool {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return false
	}
	if a.identityErr != nil || a.identity == nil {
		writeError(w, http.StatusInternalServerError, "identity protection unavailable")
		return false
	}
	return true
}

// identityEmailAllowed limits how often anyone can have a link sent to an
// address: once a minute, and maxIdentityEmails times within a link's lifetime.
// Because the longer window is that lifetime, a refused request always leaves
// the newest link unexpired, so asking on someone's behalf cannot keep them out.
func identityEmailAllowed(ctx context.Context, tx pgx.Tx, identityID, purpose string, lifetime time.Duration) bool {
	var allowed bool
	err := tx.QueryRow(ctx, `
		select count(*) < $4 and count(*) filter (where created_at > now() - $5 * interval '1 second') = 0
		from identity_challenges
		where email_identity_id = $1 and purpose = $2 and created_at > now() - $3 * interval '1 second'
	`, identityID, purpose, lifetime.Seconds(), maxIdentityEmails, identityEmailInterval.Seconds()).Scan(&allowed)
	return err == nil && allowed
}

func (a *App) createIdentityChallenge(ctx context.Context, tx pgx.Tx, personID, identityID, email, purpose string, lifetime time.Duration) error {
	if _, err := tx.Exec(ctx, `
		update identity_challenges set consumed_at = now()
		where email_identity_id = $1 and purpose = $2 and consumed_at is null
	`, identityID, purpose); err != nil {
		return fmt.Errorf("expire prior identity challenge: %w", err)
	}
	token, hashed, err := newToken()
	if err != nil {
		return err
	}
	var challengeID string
	if err := tx.QueryRow(ctx, `
		insert into identity_challenges (person_id, email_identity_id, purpose, token_hash, expires_at)
		values ($1, $2, $3, $4, $5)
		returning id
	`, personID, identityID, purpose, hashed, time.Now().UTC().Add(lifetime)).Scan(&challengeID); err != nil {
		return fmt.Errorf("insert identity challenge: %w", err)
	}
	path := "/verify-email?token=" + token
	subject := "Verify your Subcult account"
	relatedType := "identity_verification"
	again := "The page it opens asks you to choose a password. If the link has stopped working, that page can send you a new one."
	if purpose == identityRecoverPurpose {
		path = "/recover-password?token=" + token
		subject = "Recover your Subcult account"
		relatedType = "identity_recovery"
		again = "If it has stopped working, ask for a new one on the sign-in page."
	}
	body := fmt.Sprintf("%s\n\n%s%s\n\nThe link works once, within %d minutes. %s\n\nIf you did not ask for this, you can ignore this email.",
		subject, strings.TrimRight(a.config.PublicWebURL, "/"), path, int(lifetime.Minutes()), again)
	txCtx := context.WithValue(ctx, txContextKey{}, tx)
	if _, err := a.enqueueEmail(txCtx, consentPurposeTransactional, outgoingEmail{Recipient: email, Subject: subject, Body: body, RelatedType: relatedType, RelatedID: challengeID}); err != nil {
		return fmt.Errorf("enqueue identity email: %w", err)
	}
	return nil
}

func consumeIdentityChallenge(ctx context.Context, tx pgx.Tx, token, purpose string) (string, string, error) {
	var challengeID, personID, identityID string
	err := tx.QueryRow(ctx, `
		select id, person_id, email_identity_id
		from identity_challenges
		where token_hash = $1 and purpose = $2 and consumed_at is null and expires_at > now()
		for update
	`, tokenHash(token), purpose).Scan(&challengeID, &personID, &identityID)
	if err != nil {
		return "", "", errInvalidSession
	}
	result, err := tx.Exec(ctx, `
		update identity_challenges set consumed_at = now()
		where id = $1 and consumed_at is null
	`, challengeID)
	if err != nil || result.RowsAffected() != 1 {
		return "", "", errInvalidSession
	}
	return personID, identityID, nil
}

func issueSession(ctx context.Context, db identityQueryer, personID string) (sessionTokens, string, error) {
	accessToken, accessHash, err := newToken()
	if err != nil {
		return sessionTokens{}, "", err
	}
	refreshToken, refreshHash, err := newToken()
	if err != nil {
		return sessionTokens{}, "", err
	}
	now := time.Now().UTC()
	tokens := sessionTokens{
		AccessToken: accessToken, RefreshToken: refreshToken,
		AccessExpiresAt: now.Add(accessTokenLifetime), RefreshExpiresAt: now.Add(refreshTokenLifetime),
	}
	var familyID string
	err = db.QueryRow(ctx, `
		insert into identity_sessions (
			person_id, family_id, generation, access_token_hash, refresh_token_hash,
			access_expires_at, refresh_expires_at
		)
		values ($1, gen_random_uuid(), 0, $2, $3, $4, $5)
		returning family_id
	`, personID, accessHash, refreshHash, tokens.AccessExpiresAt, tokens.RefreshExpiresAt).Scan(&familyID)
	if err != nil {
		return sessionTokens{}, "", fmt.Errorf("insert identity session: %w", err)
	}
	return tokens, familyID, nil
}

func (a *App) rotateSession(ctx context.Context, refreshToken string) (sessionTokens, error) {
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return sessionTokens{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var sessionID, personID, familyID string
	var generation int
	var refreshExpiresAt time.Time
	var rotatedAt, revokedAt sql.NullTime
	err = tx.QueryRow(ctx, `
		select id, person_id, family_id, generation, refresh_expires_at, rotated_at, revoked_at
		from identity_sessions
		where refresh_token_hash = $1
		for update
	`, tokenHash(refreshToken)).Scan(&sessionID, &personID, &familyID, &generation, &refreshExpiresAt, &rotatedAt, &revokedAt)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return sessionTokens{}, err
	}
	if err != nil || revokedAt.Valid || time.Now().UTC().After(refreshExpiresAt) {
		return sessionTokens{}, errInvalidSession
	}
	if rotatedAt.Valid {
		if _, err := tx.Exec(ctx, `
			update identity_sessions
			set revoked_at = coalesce(revoked_at, now()), reuse_detected_at = coalesce(reuse_detected_at, now())
			where family_id = $1
		`, familyID); err != nil {
			return sessionTokens{}, err
		}
		if err := a.recordAuthEvent(ctx, tx, personID, familyID, "session_reuse_detected"); err != nil {
			return sessionTokens{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return sessionTokens{}, err
		}
		return sessionTokens{}, errInvalidSession
	}

	accessToken, accessHash, err := newToken()
	if err != nil {
		return sessionTokens{}, err
	}
	newRefreshToken, refreshHash, err := newToken()
	if err != nil {
		return sessionTokens{}, err
	}
	now := time.Now().UTC()
	tokens := sessionTokens{
		AccessToken: accessToken, RefreshToken: newRefreshToken,
		AccessExpiresAt: now.Add(accessTokenLifetime), RefreshExpiresAt: now.Add(refreshTokenLifetime),
	}
	var replacementID string
	if err := tx.QueryRow(ctx, `
		insert into identity_sessions (
			person_id, family_id, generation, access_token_hash, refresh_token_hash,
			access_expires_at, refresh_expires_at
		)
		values ($1, $2, $3, $4, $5, $6, $7)
		returning id
	`, personID, familyID, generation+1, accessHash, refreshHash, tokens.AccessExpiresAt, tokens.RefreshExpiresAt).Scan(&replacementID); err != nil {
		return sessionTokens{}, err
	}
	if _, err := tx.Exec(ctx, `
		update identity_sessions
		set rotated_at = now(), replaced_by_session_id = $2
		where id = $1 and rotated_at is null
	`, sessionID, replacementID); err != nil {
		return sessionTokens{}, err
	}
	if err := a.recordAuthEvent(ctx, tx, personID, familyID, "session_rotated"); err != nil {
		return sessionTokens{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return sessionTokens{}, err
	}
	return tokens, nil
}

func (a *App) recordAuthEvent(ctx context.Context, db identityQueryer, personID, familyID, eventType string) error {
	var person, family any
	if personID != "" {
		person = personID
	}
	if familyID != "" {
		family = familyID
	}
	_, err := db.Exec(ctx, `
		insert into auth_audit_events (person_id, session_family_id, event_type)
		values ($1, $2, $3)
	`, person, family, eventType)
	return err
}

func hashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s$%s", passwordScheme, string(hash)), nil
}

func verifyPassword(password, hash string) (bool, string) {
	if !strings.HasPrefix(hash, passwordScheme+"$") {
		return false, ""
	}
	stored := strings.TrimPrefix(hash, passwordScheme+"$")
	return bcrypt.CompareHashAndPassword([]byte(stored), []byte(password)) == nil, ""
}

func newToken() (string, string, error) {
	raw := make([]byte, sessionTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", "", fmt.Errorf("generate random token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	return token, tokenHash(token), nil
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func normalizeEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

func normalizeDisplayName(displayName *string) *string {
	if displayName == nil {
		return nil
	}
	value := strings.TrimSpace(*displayName)
	if value == "" {
		return nil
	}
	return &value
}

// validEmail takes a normalized address and accepts one that mail can be sent to.
func validEmail(email string) bool {
	address, err := mail.ParseAddress(email)
	return err == nil && address.Address == email && len(email) <= maxEmailBytes
}

// passwordProblem says why a new password is not accepted, or nothing.
func passwordProblem(password string) string {
	if len(password) < 8 {
		return "password must be at least 8 characters"
	}
	if len(password) > maxPasswordBytes {
		return "password must be at most 72 characters"
	}
	return ""
}

func decodeJSON(r *http.Request, value any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(value)
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func (a *App) loadCurrentUser(ctx context.Context, personID string) (CurrentUserDTO, error) {
	var user userRow
	var ciphertext []byte
	err := a.db.QueryRow(ctx, `
		select p.id, p.display_name, ei.email_ciphertext
		from people p
		join email_identities ei on ei.person_id = p.id
		where p.id = $1 and ei.verified_at is not null
	`, personID).Scan(&user.ID, &user.DisplayName, &ciphertext)
	if err != nil {
		return CurrentUserDTO{}, err
	}
	user.Email, err = a.identity.revealEmail(ciphertext)
	if err != nil {
		return CurrentUserDTO{}, err
	}

	result := CurrentUserDTO{ID: user.ID, Email: user.Email, Workspaces: []WorkspaceSummaryDTO{}}
	if user.DisplayName.Valid {
		result.DisplayName = &user.DisplayName.String
	}
	rows, err := a.db.Query(ctx, `
		select w.id, w.name, wm.role
		from workspace_members wm
		join workspaces w on w.id = wm.workspace_id
		where wm.person_id = $1 and wm.removed_at is null and wm.revoked_at is null
		  and (wm.expires_at is null or wm.expires_at > clock_timestamp())
		order by w.created_at, w.name
	`, personID)
	if err != nil {
		return CurrentUserDTO{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var row workspaceSummaryRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Role); err != nil {
			return CurrentUserDTO{}, err
		}
		result.Workspaces = append(result.Workspaces, WorkspaceSummaryDTO{ID: row.ID, Name: row.Name, Role: row.Role})
	}
	if err := rows.Err(); err != nil {
		return CurrentUserDTO{}, err
	}
	result.Invitations, err = a.loadPendingInvitations(ctx, personID)
	return result, err
}

func (a *App) cookieSecure() bool {
	environment := strings.ToLower(strings.TrimSpace(a.config.AppEnv))
	return environment != "development" && environment != "test"
}
