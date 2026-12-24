package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestClientAddressIgnoresWhatTheClientSent(t *testing.T) {
	for name, tc := range map[string]struct {
		remote, want string
		forwarded    []string
	}{
		"through Cloudflare and Caddy":  {"10.20.30.200:1", "198.51.100.7", []string{"198.51.100.7, 172.20.0.249"}},
		"spoofed first entry":           {"10.20.30.200:1", "198.51.100.7", []string{"203.0.113.9, 198.51.100.7, 172.20.0.249"}},
		"spoofed private entry":         {"10.20.30.200:1", "198.51.100.7", []string{"10.9.9.9, 198.51.100.7, 172.20.0.249"}},
		"spoofed separate header":       {"10.20.30.200:1", "198.51.100.7", []string{"203.0.113.9", "198.51.100.7, 172.20.0.249"}},
		"local network through a proxy": {"10.20.30.200:1", "10.20.30.61", []string{"10.20.30.61"}},
		"public peer is not a proxy":    {"198.51.100.7:1", "198.51.100.7", []string{"203.0.113.9"}},
		"unreadable entry":              {"10.20.30.200:1", "10.20.30.200", []string{"203.0.113.9, nonsense"}},
		"no proxy":                      {"127.0.0.1:1", "127.0.0.1", nil},
		"IPv6 by network":               {"10.20.30.200:1", "2001:db8:1:2::/64", []string{"2001:db8:1:2:3:4:5:6, 172.20.0.249"}},
	} {
		r := httptest.NewRequest(http.MethodPost, "/", nil)
		r.RemoteAddr = tc.remote
		r.Header["X-Forwarded-For"] = tc.forwarded
		if got := clientAddress(r); got != tc.want {
			t.Errorf("%s: got %s, want %s", name, got, tc.want)
		}
	}
}

func TestLoginLimiterAcrossAddresses(t *testing.T) {
	now := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	l := newLoginLimiter()
	l.now = func() time.Time { return now }
	const email = "owner@example.test"
	if l.start(email, "home") != 0 {
		t.Fatal("first sign-in refused")
	}
	l.succeed(email, "home")
	for i := range maxAccountLoginFailures {
		if l.start(email, strings.Repeat("a", i+1)) != 0 {
			t.Fatalf("guess %d refused early", i+1)
		}
	}
	if l.start(email, "one more") == 0 {
		t.Fatal("guesses from many addresses are not limited")
	}
	if l.start(email, "home") != 0 {
		t.Fatal("strangers locked the owner out of a familiar address")
	}
	l.succeed(email, "home")
	l.trust(email, "new phone")
	if l.start(email, "new phone") != 0 {
		t.Fatal("a password reset did not let its address sign in")
	}
	if l.start("other@example.test", "one more") != 0 {
		t.Fatal("another account was limited")
	}
	for range maxLoginFailures {
		l.start(email, "home")
	}
	if l.start(email, "home") == 0 {
		t.Fatal("a familiar address has no limit of its own")
	}
	now = now.Add(accountLoginFailureWindow + time.Second)
	if l.start(email, "one more") != 0 {
		t.Fatal("the limit did not end")
	}
	l.undo(email, "one more")
	if l.byAccount[email].Count != 0 || l.byAddress[email+"|one more"].Count != 0 {
		t.Fatal("an undone attempt still counts")
	}
}

func TestPublicLimits(t *testing.T) {
	now := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	app := New(Config{AppEnv: "test"}, nil)
	app.public.now = func() time.Time { return now }
	send := func(address, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
		r.RemoteAddr = "10.20.30.200:4000"
		r.Header.Set("X-Forwarded-For", address)
		rec := httptest.NewRecorder()
		app.Handler().ServeHTTP(rec, r)
		return rec
	}
	const tickets, paid = "/api/public/events/show/reservations", "/api/public/events/show/paid-reservations"
	for i := range ticketLimit.most {
		if got := send("198.51.100.7", []string{tickets, paid}[i%2]).Code; got == http.StatusTooManyRequests {
			t.Fatalf("request %d was refused", i+1)
		}
	}
	for _, path := range []string{tickets, paid} {
		refused := send("198.51.100.7", path)
		if refused.Code != http.StatusTooManyRequests || refused.Header().Get("Retry-After") != "600" || !strings.Contains(refused.Body.String(), "too many tickets from your network; try again in 10 min") {
			t.Fatalf("past the limit %s answered %d %v %s", path, refused.Code, refused.Header(), refused.Body)
		}
	}
	for name, request := range map[string][2]string{
		"another network": {"198.51.100.8", tickets},
		"another route":   {"198.51.100.7", "/api/auth/signup"},
	} {
		if send(request[0], request[1]).Code == http.StatusTooManyRequests {
			t.Errorf("%s was refused", name)
		}
	}
	now = now.Add(ticketLimit.window)
	if send("198.51.100.7", tickets).Code == http.StatusTooManyRequests {
		t.Error("the limit did not end")
	}
	for range signupLimit.most + 1 {
		if send("10.20.30.61", "/api/mobile/auth/signup").Code == http.StatusTooManyRequests {
			t.Fatal("requests without a public address share one limit")
		}
	}
	links := []string{"/api/auth/verify-email", "/api/auth/recovery/complete", "/api/auth/recovery/request", "/api/auth/request-verification", "/api/auth/login"}
	for i := range accountLimit.most {
		send("198.51.100.10", links[i%len(links)])
	}
	for _, path := range links {
		if send("198.51.100.10", path).Code != http.StatusTooManyRequests {
			t.Errorf("%s has no limit", path)
		}
	}
	for range signupLimit.most {
		send("198.51.100.9", "/api/auth/signup")
	}
	if send("198.51.100.9", "/api/mobile/auth/signup").Code != http.StatusTooManyRequests {
		t.Error("the app and the site do not share the limit on sign-ups")
	}
}

func TestOversizedRequestsAreRefused(t *testing.T) {
	app := New(Config{AppEnv: "test"}, nil)
	big := `{"email":"` + strings.Repeat("a", maxRequestBytes) + `"}`
	for name, body := range map[string]io.Reader{
		"declared size":   strings.NewReader(big),
		"undeclared size": io.MultiReader(strings.NewReader(big)),
	} {
		rec := httptest.NewRecorder()
		app.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/auth/login", body))
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Errorf("%s: got %d", name, rec.Code)
		}
	}
	// An upload may be larger than other requests, so its reader has a limit too.
	var read int64
	handler := app.limitBody(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { read, _ = io.Copy(io.Discard, r.Body) }))
	r := httptest.NewRequest(http.MethodPost, "/", io.LimitReader(endless{}, 3*maxUploadRequestBytes))
	r.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	handler.ServeHTTP(httptest.NewRecorder(), r)
	if read != maxUploadRequestBytes {
		t.Errorf("upload read %d bytes", read)
	}
}

type endless struct{}

func (endless) Read(p []byte) (int, error) { return len(p), nil }

func TestHTTPServerClosesStalledRequests(t *testing.T) {
	server := NewHTTPServer("", nil)
	if server.ReadHeaderTimeout <= 0 || server.ReadTimeout <= 0 || server.WriteTimeout <= server.ReadTimeout || server.IdleTimeout <= 0 {
		t.Fatalf("server is missing a timeout: %+v", server)
	}
}
