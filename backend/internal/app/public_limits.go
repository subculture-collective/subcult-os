package app

import (
	"fmt"
	"math"
	"net/http"
	"sync"
	"time"
)

// A publicLimit is how often one network may use a route that needs no sign-in.
type publicLimit struct {
	what   string
	most   int
	window time.Duration
}

// These stop a script that takes every ticket of a show or sends our email to strangers.
// They leave room for a venue's wifi and for a phone network that many guests share.
var (
	ticketLimit      = publicLimit{"tickets", 60, 10 * time.Minute}
	signupLimit      = publicLimit{"sign-ups", 30, time.Hour}
	applicationLimit = publicLimit{"applications", 30, time.Hour}
)

// publicLimiter keeps its counts in memory, like loginLimiter.
type publicLimiter struct {
	mu     sync.Mutex
	now    func() time.Time
	counts map[publicLimit]map[string]attemptCount
}

func newPublicLimiter() *publicLimiter {
	return &publicLimiter{now: time.Now, counts: map[publicLimit]map[string]attemptCount{}}
}

// take counts a request, or returns how long to wait when it is refused.
func (l *publicLimiter) take(limit publicLimit, address string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if l.counts[limit] == nil {
		l.counts[limit] = map[string]attemptCount{}
	}
	if wait := l.counts[limit][address].LockedUntil.Sub(now); wait > 0 {
		return wait
	}
	countAttempt(l.counts[limit], address, now, limit.window, limit.most, limit.window)
	return 0
}

// limited refuses a network's requests past the limit. A request without a public
// address is let through: it comes from the local network, or from a proxy that does
// not pass the address on, and then one limit would count for every guest together.
func (a *App) limited(limit publicLimit, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if address, public := clientNetwork(r); public {
			if wait := a.public.take(limit, address); wait > 0 {
				w.Header().Set("Retry-After", fmt.Sprintf("%.0f", math.Ceil(wait.Seconds())))
				writeError(w, http.StatusTooManyRequests, fmt.Sprintf("too many %s from your network; try again in %.0f min", limit.what, math.Ceil(wait.Minutes())))
				return
			}
		}
		next(w, r)
	}
}
