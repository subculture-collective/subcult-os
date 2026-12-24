package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func loginFrom(app *App, forwarded, email, password string) int {
	r := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(fmt.Sprintf(`{"email":%q,"password":%q}`, email, password)))
	r.RemoteAddr = "10.20.30.200:4000"
	r.Header.Set("X-Forwarded-For", forwarded)
	rec := httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, r)
	return rec.Code
}

func TestLoginLockoutSurvivesChangingForwardedHeader(t *testing.T) {
	fx := newLifecycleFixture(t)
	email := fx.email("spoof")
	signupAndVerifyCookie(t, fx.app, email, "Spoof")
	for i := range maxLoginFailures {
		if code := loginFrom(fx.app, fmt.Sprintf("203.0.113.%d, 198.51.100.7, 172.20.0.249", i), email, "wrong-password"); code != http.StatusUnauthorized {
			t.Fatalf("guess %d got %d", i+1, code)
		}
	}
	if code := loginFrom(fx.app, "203.0.113.99, 198.51.100.7, 172.20.0.249", email, "wrong-password"); code != http.StatusTooManyRequests {
		t.Fatalf("changing the header reset the count: %d", code)
	}
	if code := loginFrom(fx.app, "192.0.2.4, 172.20.0.249", email, "secret1234"); code != http.StatusOK {
		t.Fatalf("the owner's own address got %d", code)
	}
}

func TestConcurrentLoginsCannotShareAGuess(t *testing.T) {
	fx := newLifecycleFixture(t)
	email := fx.email("burst")
	signupAndVerifyCookie(t, fx.app, email, "Burst")
	var wait sync.WaitGroup
	codes := make(chan int, 20)
	for range 20 {
		wait.Go(func() { codes <- loginFrom(fx.app, "198.51.100.8, 172.20.0.249", email, "wrong-password") })
	}
	wait.Wait()
	close(codes)
	checked := 0
	for code := range codes {
		if code == http.StatusUnauthorized {
			checked++
		}
	}
	if checked != maxLoginFailures {
		t.Fatalf("%d passwords were checked, want %d", checked, maxLoginFailures)
	}
}

func TestLoginKeepsNoAddressThatNoAccountCanHave(t *testing.T) {
	fx := newLifecycleFixture(t)
	if code := loginFrom(fx.app, "203.0.113.9", strings.Repeat("a", maxEmailBytes)+"@example.test", "wrong-password"); code != http.StatusBadRequest {
		t.Fatalf("login answered %d", code)
	}
	if kept := len(fx.app.logins.byAccount) + len(fx.app.logins.byAddress); kept != 0 {
		t.Fatalf("the limiter kept %d entries", kept)
	}
}
