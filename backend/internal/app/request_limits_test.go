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
	if l.byAccount[email].Failures != 0 || l.byAddress[email+"|one more"].Failures != 0 {
		t.Fatal("an undone attempt still counts")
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
