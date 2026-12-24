package app

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const (
	maxLoginFailures   = 5
	loginFailureWindow = 5 * time.Minute
	loginLockout       = 5 * time.Minute
	// Failures for one email from every unfamiliar address together.
	maxAccountLoginFailures   = 30
	accountLoginFailureWindow = time.Hour
	familiarAddressLifetime   = 90 * 24 * time.Hour
	// Expired entries are dropped once a map reaches this size.
	limiterSweepSize = 10_000
)

// loginLimiter limits password guesses per email and address, and per email
// across addresses. An address that has signed in to the account, or reset its
// password, skips the second limit, so strangers cannot keep its owner out.
//
// Counts are kept in memory: the API runs as one process, and only a deploy or
// a crash clears them.
type loginLimiter struct {
	mu        sync.Mutex
	now       func() time.Time
	byAddress map[string]attemptCount
	byAccount map[string]attemptCount
	familiar  map[string]time.Time
}

type attemptCount struct {
	Count       int
	First       time.Time
	LockedUntil time.Time
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{now: time.Now, byAddress: map[string]attemptCount{}, byAccount: map[string]attemptCount{}, familiar: map[string]time.Time{}}
}

// start counts an attempt as failed before the password is checked, so requests
// sent at the same moment cannot share one guess. It returns how long to wait
// when the attempt is refused.
func (l *loginLimiter) start(email, address string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	key := email + "|" + address
	familiar := now.Before(l.familiar[key])
	if wait := l.byAddress[key].LockedUntil.Sub(now); wait > 0 {
		return wait
	}
	if !familiar {
		if wait := l.byAccount[email].LockedUntil.Sub(now); wait > 0 {
			return wait
		}
		countAttempt(l.byAccount, email, now, accountLoginFailureWindow, maxAccountLoginFailures, accountLoginFailureWindow)
	}
	countAttempt(l.byAddress, key, now, loginFailureWindow, maxLoginFailures, loginLockout)
	return 0
}

// undo takes back an attempt that was not a wrong password.
func (l *loginLimiter) undo(email, address string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.undoLocked(email, address)
}

func (l *loginLimiter) undoLocked(email, address string) {
	key := email + "|" + address
	uncountAttempt(l.byAddress, key, maxLoginFailures)
	if !l.now().Before(l.familiar[key]) {
		uncountAttempt(l.byAccount, email, maxAccountLoginFailures)
	}
}

// succeed takes back the attempt, clears this address and remembers it.
func (l *loginLimiter) succeed(email, address string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.undoLocked(email, address)
	l.trustLocked(email, address)
}

// trust lets the person who reset a password by email sign in from the same
// address, even while guesses from elsewhere have locked the account.
func (l *loginLimiter) trust(email, address string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.trustLocked(email, address)
}

func (l *loginLimiter) trustLocked(email, address string) {
	key, now := email+"|"+address, l.now()
	delete(l.byAddress, key)
	if len(l.familiar) >= limiterSweepSize {
		for k, until := range l.familiar {
			if !now.Before(until) {
				delete(l.familiar, k)
			}
		}
	}
	l.familiar[key] = now.Add(familiarAddressLifetime)
}

func countAttempt(attempts map[string]attemptCount, key string, now time.Time, window time.Duration, limit int, lockout time.Duration) {
	attempt, seen := attempts[key]
	if !seen && len(attempts) >= limiterSweepSize {
		for k, old := range attempts {
			if now.Sub(old.First) > window && !now.Before(old.LockedUntil) {
				delete(attempts, k)
			}
		}
	}
	if !attempt.LockedUntil.IsZero() || now.Sub(attempt.First) > window {
		attempt = attemptCount{First: now}
	}
	attempt.Count++
	if attempt.Count >= limit {
		attempt.LockedUntil = now.Add(lockout)
	}
	attempts[key] = attempt
}

func uncountAttempt(attempts map[string]attemptCount, key string, limit int) {
	attempt, seen := attempts[key]
	if !seen {
		return
	}
	attempt.Count--
	if attempt.Count < limit {
		attempt.LockedUntil = time.Time{}
	}
	if attempt.Count <= 0 {
		delete(attempts, key)
		return
	}
	attempts[key] = attempt
}

// clientAddress names the network a request came from. A client can put
// anything at the start of X-Forwarded-For, and each proxy adds the address it
// saw at the end. The proxies here (cloudflared, Caddy, nginx) are on private
// networks, so the client is the last public address. Without one, the request
// came from the local network and the last entry is used. IPv6 clients are
// counted by /64, because one customer usually holds that many addresses.
func clientAddress(r *http.Request) string {
	address, _ := clientNetwork(r)
	return address
}

// clientNetwork also says whether the address is a public one.
func clientNetwork(r *http.Request) (address string, public bool) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return host, false
	}
	client := peer.Unmap()
	if !privateAddress(client) {
		return addressNetwork(client), true
	}
	entries := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(entries) - 1; i >= 0; i-- {
		entry, err := netip.ParseAddr(strings.TrimSpace(entries[i]))
		if err != nil {
			break
		}
		entry = entry.Unmap()
		if !privateAddress(entry) {
			return addressNetwork(entry), true
		}
		if i == len(entries)-1 {
			client = entry
		}
	}
	return addressNetwork(client), false
}

func privateAddress(address netip.Addr) bool {
	return address.IsPrivate() || address.IsLoopback() || address.IsLinkLocalUnicast()
}

func addressNetwork(address netip.Addr) string {
	if address.Is6() {
		if prefix, err := address.WithZone("").Prefix(64); err == nil {
			return prefix.String()
		}
	}
	return address.String()
}
