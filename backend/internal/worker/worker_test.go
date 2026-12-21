package worker

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"git.subcult.tv/PatrickFanella/subcult-os/internal/app"
)

func TestWatchBacksOffAfterFailuresAndRecovers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		began := time.Now()
		var at []time.Duration
		var stdout, stderr strings.Builder
		code := run(ctx, Options{Name: "test", Watch: true, Interval: 10 * time.Second}, &stdout, &stderr, func(context.Context) (any, error) {
			at = append(at, time.Since(began))
			switch len(at) {
			case 1, 2, 4:
				return nil, errors.New("private row 42")
			case 5:
				defer stop()
			}
			return map[string]int{"batch": len(at)}, nil
		})
		// Two failures wait 30s and 60s, a success waits the interval, and the
		// next failure starts at 30s again.
		want := []time.Duration{0, 30 * time.Second, 90 * time.Second, 100 * time.Second, 130 * time.Second}
		if fmt.Sprint(at) != fmt.Sprint(want) {
			t.Errorf("batches ran at %v, want %v", at, want)
		}
		if code != 0 || stdout.String() != "{\"batch\":3}\n" {
			t.Errorf("code = %d, stdout = %q", code, stdout.String())
		}
		if strings.Contains(stderr.String(), "private") {
			t.Errorf("stderr shows the cause: %q", stderr.String())
		}
	})
}

func TestStopEndsTheWaitAtOnce(t *testing.T) {
	for name, err := range map[string]error{"after success": nil, "after failure": errors.New("down")} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), time.Second)
				defer cancel()
				began := time.Now()
				code := run(ctx, Options{Watch: true, Interval: time.Minute}, new(strings.Builder), new(strings.Builder), func(context.Context) (any, error) { return nil, err })
				if code != 0 || time.Since(began) != time.Second {
					t.Fatalf("code = %d after %s", code, time.Since(began))
				}
			})
		})
	}
}

func TestFailuresThatEndTheCommand(t *testing.T) {
	configError := fmt.Errorf("%w: BREVO_API_KEY is required", app.ErrWorkerConfig)
	for name, tc := range map[string]struct {
		watch bool
		err   error
	}{
		"any failure without watch":      {false, errors.New("down")},
		"configuration error with watch": {true, configError},
	} {
		calls := 0
		var stderr strings.Builder
		code := run(t.Context(), Options{Name: "test", Watch: tc.watch}, new(strings.Builder), &stderr, func(context.Context) (any, error) { calls++; return nil, tc.err })
		if code != 1 || calls != 1 {
			t.Errorf("%s: code = %d after %d batches", name, code, calls)
		}
		if tc.watch && !strings.Contains(stderr.String(), "BREVO_API_KEY") {
			t.Errorf("%s: stderr does not name the setting: %q", name, stderr.String())
		}
	}
}

func TestBatchTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		code := run(t.Context(), Options{BatchTimeout: time.Minute}, new(strings.Builder), new(strings.Builder), func(ctx context.Context) (any, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		})
		if code != 1 {
			t.Fatalf("code = %d", code)
		}
	})
}

func TestRetryDelayDoublesUpToTenMinutes(t *testing.T) {
	want := []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 10 * time.Minute, 10 * time.Minute}
	for i, expected := range want {
		if got := retryDelay(i + 1); got != expected {
			t.Fatalf("retryDelay(%d) = %s, want %s", i+1, got, expected)
		}
	}
	if got := retryDelay(1000); got != 10*time.Minute {
		t.Fatalf("retryDelay(1000) = %s, want 10m", got)
	}
}

func TestCauseIsShownWithoutAddresses(t *testing.T) {
	var stderr strings.Builder
	run(t.Context(), Options{Name: "email", ShowCause: true}, new(strings.Builder), &stderr, func(context.Context) (any, error) {
		return nil, errors.New(`send to "someone@example.test" via postgres://user:secret@db/app failed` + strings.Repeat("x", 500))
	})
	got := stderr.String()
	for _, leaked := range []string{"someone@example.test", "secret@db", "user:secret"} {
		if strings.Contains(got, leaked) {
			t.Fatalf("stderr leaks %q: %q", leaked, got)
		}
	}
	if !strings.Contains(got, "failed") || len(got) > 300 {
		t.Fatalf("stderr = %q", got)
	}
}
