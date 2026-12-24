package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	atprotocol "git.subcult.tv/PatrickFanella/subcult-os/internal/atproto"
	"github.com/jackc/pgx/v5/pgxpool"
)

type authTestResult struct {
	Status       int
	Body         string
	JSON         any
	AccessToken  string
	RefreshToken string
	AccessCookie *http.Cookie
}

func TestIdentityVerificationAndProtectedLookup(t *testing.T) {
	app := newIdentityTestApp(t)
	email := "Person+Verify@Example.TEST"

	signup := authJSON(t, app, http.MethodPost, "/api/auth/signup", map[string]any{"email": email}, nil, http.StatusAccepted)
	if signup.AccessToken != "" || signup.RefreshToken != "" || signup.AccessCookie != nil {
		t.Fatal("signup issued a session before email verification")
	}
	var body string
	if err := app.db.QueryRow(t.Context(), `select body from email_outbox where related_type = 'identity_verification'`).Scan(&body); err != nil || !strings.Contains(body, "works once, within 30 minutes") {
		t.Fatalf("verification email = %q, %v", body, err)
	}
	token := latestIdentityToken(t, app, "identity_verification")
	for _, password := range []string{"", "short", strings.Repeat("long", 19)} {
		authJSON(t, app, http.MethodPost, "/api/auth/verify-email", map[string]any{"token": token, "password": password}, nil, http.StatusBadRequest)
	}
	verified := authJSON(t, app, http.MethodPost, "/api/auth/verify-email", map[string]any{"token": token, "password": "secret1234", "displayName": " Person "}, nil, http.StatusOK)
	if mustString(t, verified.JSON, "displayName") != "Person" {
		t.Fatalf("verified account = %#v", verified.JSON)
	}
	if verified.AccessToken == "" || verified.RefreshToken == "" || verified.AccessCookie == nil {
		t.Fatal("verification did not issue both session credentials")
	}
	authJSON(t, app, http.MethodPost, "/api/auth/verify-email", map[string]any{"token": token, "password": "secret1234"}, nil, http.StatusUnauthorized)

	request := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	request.Header.Set(authTokenHeader, verified.AccessToken)
	me := authRequest(t, app, request, http.StatusOK)
	if mustString(t, me.JSON, "email") != normalizeEmail(email) {
		t.Fatalf("verified identity email = %#v", me.JSON)
	}

	var ciphertext []byte
	var lookupHash string
	if err := app.db.QueryRow(t.Context(), `select email_ciphertext, email_lookup_hash from email_identities`).Scan(&ciphertext, &lookupHash); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(ciphertext), normalizeEmail(email)) || strings.Contains(lookupHash, "person") {
		t.Fatal("protected identity storage contains recognizable email")
	}
}

// Whoever opens the link from the email chooses the password. One that was stored before
// the address was confirmed, as sign-up did until this was changed, does not count.
func TestTheLinkInTheEmailDecidesThePassword(t *testing.T) {
	app := newIdentityTestApp(t)
	email := "reader@example.test"
	signUp := func(want int) {
		t.Helper()
		authJSON(t, app, http.MethodPost, "/api/auth/signup", map[string]any{"email": email}, nil, want)
	}
	logIn := func(password string, want int) {
		t.Helper()
		authJSON(t, app, http.MethodPost, "/api/auth/login", map[string]any{"email": email, "password": password}, nil, want)
	}
	signUp(http.StatusAccepted)
	logIn("secret1234", http.StatusUnauthorized)
	earlier, err := hashPassword("typed-earlier")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.db.Exec(t.Context(), `update people set password_hash = $1, display_name = 'Somebody'`, earlier); err != nil {
		t.Fatal(err)
	}
	logIn("typed-earlier", http.StatusForbidden)

	// Signing up again sends another link, no more often than asking for one does.
	signUp(http.StatusAccepted)
	assertIdentityEmails(t, app, "identity_verification", 1)
	ageIdentityChallenges(t, app, "61 seconds")
	signUp(http.StatusAccepted)
	assertIdentityEmails(t, app, "identity_verification", 2)

	token := latestIdentityToken(t, app, "identity_verification")
	verified := authJSON(t, app, http.MethodPost, "/api/auth/verify-email", map[string]any{"token": token, "password": "secret1234"}, nil, http.StatusOK)
	if name := mustObject(t, verified.JSON)["displayName"]; name != nil {
		t.Errorf("the account kept the name %v from before", name)
	}
	logIn("typed-earlier", http.StatusUnauthorized)
	logIn("secret1234", http.StatusOK)
	signUp(http.StatusConflict)
	assertIdentityEmails(t, app, "identity_verification", 2)
}

func TestSignupNeedsAnAddressThatMailCanReach(t *testing.T) {
	app := newIdentityTestApp(t)
	for _, email := range []string{"", "nobody", "Name <a@example.test>", "a@example.test, b@example.test", strings.Repeat("a", 250) + "@example.test"} {
		authJSON(t, app, http.MethodPost, "/api/auth/signup", map[string]any{"email": email}, nil, http.StatusBadRequest)
	}
}

// Someone whose link expired asks for another, and the reply never says whether
// the address has an account.
func TestRequestingANewVerificationLink(t *testing.T) {
	app := newIdentityTestApp(t)
	email := "late@example.test"
	authJSON(t, app, http.MethodPost, "/api/auth/signup", map[string]any{"email": email}, nil, http.StatusAccepted)
	expired := latestIdentityToken(t, app, "identity_verification")
	ageIdentityChallenges(t, app, "31 minutes")
	authJSON(t, app, http.MethodPost, "/api/auth/verify-email", map[string]any{"token": expired, "password": "secret1234"}, nil, http.StatusUnauthorized)

	unknown := authJSON(t, app, http.MethodPost, "/api/auth/request-verification", map[string]any{"email": "nobody@example.test"}, nil, http.StatusAccepted)
	known := authJSON(t, app, http.MethodPost, "/api/auth/request-verification", map[string]any{"email": " LATE@example.test "}, nil, http.StatusAccepted)
	if known.Body != unknown.Body {
		t.Fatalf("replies differ for a known and an unknown address: %q and %q", known.Body, unknown.Body)
	}
	assertIdentityEmails(t, app, "identity_verification", 2)
	fresh := latestIdentityToken(t, app, "identity_verification")
	authJSON(t, app, http.MethodPost, "/api/auth/verify-email", map[string]any{"token": expired, "password": "secret1234"}, nil, http.StatusUnauthorized)
	authJSON(t, app, http.MethodPost, "/api/auth/verify-email", map[string]any{"token": fresh, "password": "secret1234"}, nil, http.StatusOK)

	ageIdentityChallenges(t, app, "31 minutes")
	authJSON(t, app, http.MethodPost, "/api/auth/request-verification", map[string]any{"email": email}, nil, http.StatusAccepted)
	assertIdentityEmails(t, app, "identity_verification", 2)
}

func TestIdentityEmailsAreLimitedPerAddress(t *testing.T) {
	for _, link := range []struct{ purpose, request, use string }{
		{"identity_verification", "/api/auth/request-verification", "/api/auth/verify-email"},
		{"identity_recovery", "/api/auth/recovery/request", "/api/auth/recovery/complete"},
	} {
		t.Run(link.purpose, func(t *testing.T) {
			app := newIdentityTestApp(t)
			email := "often@example.test"
			ask := func() {
				t.Helper()
				authJSON(t, app, http.MethodPost, link.request, map[string]any{"email": email}, nil, http.StatusAccepted)
			}
			// Signing up sends the first verification link.
			if link.purpose == "identity_recovery" {
				signupAndVerifyIdentity(t, app, email)
				ask()
			} else {
				authJSON(t, app, http.MethodPost, "/api/auth/signup", map[string]any{"email": email}, nil, http.StatusAccepted)
			}
			ask()
			assertIdentityEmails(t, app, link.purpose, 1)
			for sent := 2; sent <= maxIdentityEmails; sent++ {
				ageIdentityChallenges(t, app, "61 seconds")
				ask()
				assertIdentityEmails(t, app, link.purpose, sent)
			}
			ageIdentityChallenges(t, app, "61 seconds")
			ask()
			assertIdentityEmails(t, app, link.purpose, maxIdentityEmails)

			// The newest link still works while more are refused.
			body := map[string]any{"token": latestIdentityToken(t, app, link.purpose)}
			if link.purpose == "identity_recovery" {
				body["newPassword"] = "new-secret-1234"
			} else {
				body["password"] = "secret1234"
			}
			authJSON(t, app, http.MethodPost, link.use, body, nil, http.StatusOK)
		})
	}
}

// ageIdentityChallenges makes every link older, as if that much time had passed.
func ageIdentityChallenges(t *testing.T, app *App, by string) {
	t.Helper()
	if _, err := app.db.Exec(t.Context(), `
		update identity_challenges set created_at = created_at - $1::interval, expires_at = expires_at - $1::interval
	`, by); err != nil {
		t.Fatal(err)
	}
}

func assertIdentityEmails(t *testing.T, app *App, relatedType string, want int) {
	t.Helper()
	var got int
	if err := app.db.QueryRow(t.Context(), `select count(*) from email_outbox where related_type = $1`, relatedType).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("%s emails = %d, want %d", relatedType, got, want)
	}
}

// A database outage says nothing about the token, so clients must be able to
// tell it from a refused session.
func TestRefreshDuringAnOutageKeepsTheSession(t *testing.T) {
	app := newIdentityTestApp(t)
	first := signupAndVerifyIdentity(t, app, "outage@example.test")
	refresh := func(app *App) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", strings.NewReader(`{}`))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set(refreshTokenHeader, first.RefreshToken)
		response := httptest.NewRecorder()
		app.Handler().ServeHTTP(response, request)
		return response
	}

	closed, err := pgxpool.NewWithConfig(t.Context(), app.db.Config())
	if err != nil {
		t.Fatal(err)
	}
	closed.Close()
	if response := refresh(New(app.config, closed)); response.Code != http.StatusServiceUnavailable || len(response.Result().Cookies()) != 0 {
		t.Fatalf("outage refresh = %d, cookies = %v", response.Code, response.Result().Cookies())
	}
	if response := refresh(app); response.Code != http.StatusOK {
		t.Fatalf("refresh after the outage = %d %s", response.Code, response.Body)
	}
}

func TestRotatedRefreshReplayRevokesDescendants(t *testing.T) {
	app := newIdentityTestApp(t)
	first := signupAndVerifyIdentity(t, app, "rotate@example.test")

	refreshRequest := httptest.NewRequest(http.MethodPost, "/api/mobile/auth/refresh", bytes.NewReader([]byte(`{}`)))
	refreshRequest.Header.Set("Content-Type", "application/json")
	refreshRequest.Header.Set(refreshTokenHeader, first.RefreshToken)
	second := authRequest(t, app, refreshRequest, http.StatusOK)
	if second.AccessToken == "" || second.RefreshToken == "" || second.RefreshToken == first.RefreshToken {
		t.Fatalf("refresh did not rotate credentials: %#v", second)
	}

	assertAccessStatus(t, app, first.AccessToken, http.StatusUnauthorized)
	assertAccessStatus(t, app, second.AccessToken, http.StatusOK)

	replayRequest := httptest.NewRequest(http.MethodPost, "/api/mobile/auth/refresh", bytes.NewReader([]byte(`{}`)))
	replayRequest.Header.Set("Content-Type", "application/json")
	replayRequest.Header.Set(refreshTokenHeader, first.RefreshToken)
	authRequest(t, app, replayRequest, http.StatusUnauthorized)
	assertAccessStatus(t, app, second.AccessToken, http.StatusUnauthorized)

	var revoked, reuse int
	if err := app.db.QueryRow(t.Context(), `
		select count(*) filter (where revoked_at is not null), count(*) filter (where reuse_detected_at is not null)
		from identity_sessions
	`).Scan(&revoked, &reuse); err != nil {
		t.Fatal(err)
	}
	if revoked != 2 || reuse != 2 {
		t.Fatalf("family replay state revoked=%d reuse=%d, want 2/2", revoked, reuse)
	}
}

func TestSessionExpiryLogoutAndRevokeAll(t *testing.T) {
	app := newIdentityTestApp(t)
	first := signupAndVerifyIdentity(t, app, "sessions@example.test")
	second := authJSON(t, app, http.MethodPost, "/api/auth/login", map[string]any{
		"email": "sessions@example.test", "password": "secret1234",
	}, nil, http.StatusOK)

	logout := httptest.NewRequest(http.MethodPost, "/api/mobile/auth/logout", bytes.NewReader([]byte(`{}`)))
	logout.Header.Set(authTokenHeader, first.AccessToken)
	logout.Header.Set(refreshTokenHeader, first.RefreshToken)
	authRequest(t, app, logout, http.StatusOK)
	assertAccessStatus(t, app, first.AccessToken, http.StatusUnauthorized)
	assertAccessStatus(t, app, second.AccessToken, http.StatusOK)

	logoutAll := httptest.NewRequest(http.MethodPost, "/api/mobile/auth/logout-all", bytes.NewReader([]byte(`{}`)))
	logoutAll.Header.Set(authTokenHeader, second.AccessToken)
	authRequest(t, app, logoutAll, http.StatusOK)
	assertAccessStatus(t, app, second.AccessToken, http.StatusUnauthorized)

	third := authJSON(t, app, http.MethodPost, "/api/auth/login", map[string]any{
		"email": "sessions@example.test", "password": "secret1234",
	}, nil, http.StatusOK)
	if _, err := app.db.Exec(t.Context(), `update identity_sessions set access_expires_at = now() - interval '1 second' where access_token_hash = $1`, tokenHash(third.AccessToken)); err != nil {
		t.Fatal(err)
	}
	assertAccessStatus(t, app, third.AccessToken, http.StatusUnauthorized)
	if _, err := app.db.Exec(t.Context(), `update identity_sessions set refresh_expires_at = now() - interval '1 second' where refresh_token_hash = $1`, tokenHash(third.RefreshToken)); err != nil {
		t.Fatal(err)
	}
	expiredRefresh := httptest.NewRequest(http.MethodPost, "/api/mobile/auth/refresh", bytes.NewReader([]byte(`{}`)))
	expiredRefresh.Header.Set(refreshTokenHeader, third.RefreshToken)
	authRequest(t, app, expiredRefresh, http.StatusUnauthorized)
}

func TestPasswordRecoveryRevokesSessions(t *testing.T) {
	app := newIdentityTestApp(t)
	session := signupAndVerifyIdentity(t, app, "recover@example.test")
	authJSON(t, app, http.MethodPost, "/api/auth/recovery/request", map[string]any{"email": "missing@example.test"}, nil, http.StatusAccepted)
	authJSON(t, app, http.MethodPost, "/api/auth/recovery/request", map[string]any{"email": "recover@example.test"}, nil, http.StatusAccepted)

	token := latestIdentityToken(t, app, "identity_recovery")
	authJSON(t, app, http.MethodPost, "/api/auth/recovery/complete", map[string]any{
		"token": token, "newPassword": "new-secret-1234",
	}, nil, http.StatusOK)
	assertAccessStatus(t, app, session.AccessToken, http.StatusUnauthorized)
	authJSON(t, app, http.MethodPost, "/api/auth/login", map[string]any{
		"email": "recover@example.test", "password": "secret1234",
	}, nil, http.StatusUnauthorized)
	authJSON(t, app, http.MethodPost, "/api/auth/login", map[string]any{
		"email": "recover@example.test", "password": "new-secret-1234",
	}, nil, http.StatusOK)
	authJSON(t, app, http.MethodPost, "/api/auth/recovery/complete", map[string]any{
		"token": token, "newPassword": "another-secret",
	}, nil, http.StatusUnauthorized)
}

func TestIdentityDoesNotMergeMatchingEmailOrDID(t *testing.T) {
	app := newIdentityTestApp(t)
	first := signupAndVerifyIdentity(t, app, "unique@example.test")
	_ = first
	authJSON(t, app, http.MethodPost, "/api/auth/signup", map[string]any{
		"email": "  UNIQUE@EXAMPLE.TEST ",
	}, nil, http.StatusConflict)
	second := signupAndVerifyIdentity(t, app, "second@example.test")

	var firstPersonID, secondPersonID string
	if err := app.db.QueryRow(t.Context(), `select person_id from identity_sessions where access_token_hash = $1`, tokenHash(first.AccessToken)).Scan(&firstPersonID); err != nil {
		t.Fatal(err)
	}
	if err := app.db.QueryRow(t.Context(), `select person_id from identity_sessions where access_token_hash = $1`, tokenHash(second.AccessToken)).Scan(&secondPersonID); err != nil {
		t.Fatal(err)
	}
	if _, err := app.db.Exec(t.Context(), `insert into did_links (person_id, did, verified_at) values ($1, 'did:plc:identitytest', now())`, firstPersonID); err != nil {
		t.Fatal(err)
	}
	if _, err := app.db.Exec(t.Context(), `insert into did_links (person_id, did, verified_at) values ($1, 'did:plc:identitytest', now())`, secondPersonID); !isUniqueViolation(err) {
		t.Fatalf("cross-account DID claim error = %v, want unique violation", err)
	}
}

func TestIdentityATProtoStartBindsAuthenticatedPerson(t *testing.T) {
	application := newIdentityTestApp(t)
	session := signupAndVerifyIdentity(t, application, "atproto-link@example.test")
	flow := &fakeATProtoLinkFlow{}
	application.config.ATProtoOAuthEnabled = true
	application.atprotoFlow = flow
	application.atprotoFlowErr = nil

	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/atproto/start", strings.NewReader(`{"identifier":"User.Example.COM"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(authTokenHeader, session.AccessToken)
	recorder := httptest.NewRecorder()
	application.Handler().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || recorder.Body.String() != "{\"authorizationUrl\":\"https://auth.example/authorize\"}\n" {
		t.Fatalf("unexpected start response: %d %s", recorder.Code, recorder.Body)
	}
	if cookies := recorder.Result().Cookies(); len(cookies) != 1 || cookies[0].Name != atprotoStateCookie || cookies[0].Value != "state-1" || cookies[0].Path != atprotoCallbackPath || !cookies[0].HttpOnly {
		t.Fatalf("start cookies = %v", cookies)
	}
	var wantPersonID string
	if err := application.db.QueryRow(t.Context(), `select person_id from identity_sessions where access_token_hash = $1`, tokenHash(session.AccessToken)).Scan(&wantPersonID); err != nil {
		t.Fatal(err)
	}
	if flow.startPersonID != wantPersonID || flow.startIdentifier != "user.example.com" {
		t.Fatalf("flow start = person %q identifier %q, want %q and normalized handle", flow.startPersonID, flow.startIdentifier, wantPersonID)
	}

	badRequest := httptest.NewRequest(http.MethodPost, "/api/v1/auth/atproto/start", strings.NewReader(`{"identifier":"@not-valid"}`))
	badRequest.Header.Set("Content-Type", "application/json")
	badRequest.Header.Set(authTokenHeader, session.AccessToken)
	authRequest(t, application, badRequest, http.StatusBadRequest)
}

func TestIdentityATProtoLinkListAndUnlink(t *testing.T) {
	application := newIdentityTestApp(t)
	session := signupAndVerifyIdentity(t, application, "atproto-status@example.test")
	var personID string
	if err := application.db.QueryRow(t.Context(), `select person_id from identity_sessions where access_token_hash = $1`, tokenHash(session.AccessToken)).Scan(&personID); err != nil {
		t.Fatal(err)
	}
	store, err := atprotocol.NewOAuthStore(application.db, "", "", "identity-atproto-status-test")
	if err != nil {
		t.Fatal(err)
	}
	application.config.ATProtoOAuthEnabled = true
	application.atprotoStore = store
	application.atprotoFlowErr = nil
	did := "did:plc:identityatprotostatus"
	if _, err := application.db.Exec(t.Context(), `
		insert into did_links (person_id, did, handle, verified_at)
		values ($1, $2, 'linked.example.com', now())
	`, personID, did); err != nil {
		t.Fatal(err)
	}
	listRequest := httptest.NewRequest(http.MethodGet, "/api/v1/auth/atproto/links", nil)
	listRequest.Header.Set(authTokenHeader, session.AccessToken)
	listed := authRequest(t, application, listRequest, http.StatusOK)
	listedJSON, ok := listed.JSON.(map[string]any)
	if !ok {
		t.Fatalf("unexpected links response: %#v", listed.JSON)
	}
	links, ok := listedJSON["links"].([]any)
	if !ok || len(links) != 1 || mustString(t, links[0], "did") != did || mustString(t, links[0], "handle") != "linked.example.com" {
		t.Fatalf("unexpected links: %#v", listed.JSON)
	}

	unlinkRequest := httptest.NewRequest(http.MethodDelete, "/api/v1/auth/atproto/links/"+url.PathEscape(did), nil)
	unlinkRequest.Header.Set(authTokenHeader, session.AccessToken)
	authRequest(t, application, unlinkRequest, http.StatusNoContent)
	var status string
	if err := application.db.QueryRow(t.Context(), `select status from did_links where person_id = $1 and did = $2`, personID, did).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "revoked" {
		t.Fatalf("link status = %q", status)
	}
	authRequest(t, application, unlinkRequest, http.StatusNotFound)
	invalidRequest := httptest.NewRequest(http.MethodDelete, "/api/v1/auth/atproto/links/not-a-did", nil)
	invalidRequest.Header.Set(authTokenHeader, session.AccessToken)
	authRequest(t, application, invalidRequest, http.StatusBadRequest)
}

func newIdentityTestApp(t *testing.T) *App {
	t.Helper()
	pool := newMigrationTestPool(t)
	if err := RunMigrations(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	return New(Config{AppEnv: "test", PublicWebURL: "http://public.test", SessionSecret: "identity-test-secret"}, pool)
}

func signupAndVerifyIdentity(t *testing.T, app *App, email string) authTestResult {
	t.Helper()
	authJSON(t, app, http.MethodPost, "/api/auth/signup", map[string]any{"email": email}, nil, http.StatusAccepted)
	token := latestIdentityTokenForRecipient(t, app, "identity_verification", email)
	return authJSON(t, app, http.MethodPost, "/api/auth/verify-email", map[string]any{"token": token, "password": "secret1234", "displayName": "Identity Test"}, nil, http.StatusOK)
}

func latestIdentityToken(t *testing.T, app *App, relatedType string) string {
	t.Helper()
	return latestIdentityTokenForRecipient(t, app, relatedType, "")
}

func latestIdentityTokenForRecipient(t *testing.T, app *App, relatedType, email string) string {
	t.Helper()
	var body string
	if err := app.db.QueryRow(t.Context(), `
		select body from email_outbox
		where related_type = $1 and ($2 = '' or recipient_email = $2)
		order by created_at desc limit 1
	`, relatedType, normalizeEmail(email)).Scan(&body); err != nil {
		t.Fatal(err)
	}
	_, link, _ := strings.Cut(body, "\n\n")
	link, _, _ = strings.Cut(link, "\n")
	parsed, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	token := parsed.Query().Get("token")
	if token == "" {
		t.Fatalf("identity email URL has no token: %q", body)
	}
	return token
}

func TestSignupFixturesSelectRequestedRecipient(t *testing.T) {
	app := newIdentityTestApp(t)
	signupAndVerifyCookie(t, app, "earlier@example.test", "Earlier")
	// A different recipient must not win a global timestamp sort, even if the
	// database clock moved backwards between the two signup transactions.
	if _, err := app.db.Exec(t.Context(), `update email_outbox set created_at = now() + interval '1 day'`); err != nil {
		t.Fatal(err)
	}
	cookie := signupAndVerifyCookie(t, app, "cookie@example.test", "Cookie")
	if email := mustString(t, getJSON(t, app, cookie, "/api/me", http.StatusOK).JSON, "email"); email != "cookie@example.test" {
		t.Fatalf("cookie fixture signed in another recipient: %s", email)
	}
	identity := signupAndVerifyIdentity(t, app, "Identity@Example.TEST")
	if email := mustString(t, identity.JSON, "email"); email != "identity@example.test" {
		t.Fatalf("identity fixture signed in another recipient: %s", email)
	}
}

func assertAccessStatus(t *testing.T, app *App, accessToken string, status int) {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	request.Header.Set(authTokenHeader, accessToken)
	authRequest(t, app, request, status)
}

func authJSON(t *testing.T, app *App, method, path string, payload any, headers map[string]string, wantStatus int) authTestResult {
	t.Helper()
	if strings.HasPrefix(path, "/api/auth/") {
		path = "/api/mobile" + strings.TrimPrefix(path, "/api")
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(method, path, bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	return authRequest(t, app, request, wantStatus)
}

func authRequest(t *testing.T, app *App, request *http.Request, wantStatus int) authTestResult {
	t.Helper()
	recorder := httptest.NewRecorder()
	app.Handler().ServeHTTP(recorder, request)
	if recorder.Code != wantStatus {
		t.Fatalf("%s %s status = %d, want %d: %s", request.Method, request.URL.Path, recorder.Code, wantStatus, recorder.Body.String())
	}
	result := authTestResult{
		Status: recorder.Code, Body: recorder.Body.String(),
		AccessToken: recorder.Header().Get(authTokenHeader), RefreshToken: recorder.Header().Get(refreshTokenHeader),
	}
	if strings.TrimSpace(recorder.Body.String()) != "" {
		if err := json.Unmarshal(recorder.Body.Bytes(), &result.JSON); err != nil {
			t.Fatal(err)
		}
	}
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == authCookieName {
			result.AccessCookie = cookie
		}
	}
	return result
}

func TestIdentityChallengeExpiry(t *testing.T) {
	app := newIdentityTestApp(t)
	authJSON(t, app, http.MethodPost, "/api/auth/signup", map[string]any{
		"email": "expired@example.test",
	}, nil, http.StatusAccepted)
	token := latestIdentityToken(t, app, "identity_verification")
	if _, err := app.db.Exec(t.Context(), `update identity_challenges set expires_at = $1`, time.Now().UTC().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	authJSON(t, app, http.MethodPost, "/api/auth/verify-email", map[string]any{"token": token, "password": "secret1234"}, nil, http.StatusUnauthorized)
}
