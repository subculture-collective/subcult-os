package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"regexp"
	"syscall"
	"time"

	"git.subcult.tv/PatrickFanella/subcult-os/internal/app"
)

func main() {
	send := flag.Bool("send", false, "explicitly send eligible transactional/announcement messages; default is aggregate status only")
	announce := flag.Bool("announce", false, "claim due scheduled announcements and enqueue their recipient email_outbox rows; does not contact the mail provider")
	watch := flag.Bool("watch", false, "repeat bounded batches every 30 seconds; requires -send or -announce")
	limit := flag.Int("limit", 10, "maximum attempts (or, with -announce, announcements) per batch (1-100)")
	flag.Parse()
	if flag.NArg() != 0 || *limit < 1 || *limit > 100 || (*watch && !*send && !*announce) || (*send && *announce) {
		fmt.Fprintln(os.Stderr, "usage: email-deliver [-send [-watch]] [-announce [-watch]] [-limit 1..100]")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	config := app.LoadConfig()
	if config.DatabaseURL == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL is required")
		os.Exit(1)
	}
	db, err := app.OpenDB(ctx, config.DatabaseURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "email database unavailable")
		os.Exit(1)
	}
	defer db.Close()
	failures := 0
	for {
		batchCtx, cancel := context.WithTimeout(ctx, time.Duration(*limit)*15*time.Second+30*time.Second)
		var result any
		var err error
		if *announce {
			result, err = app.RunAnnouncementDispatch(batchCtx, config, db, *limit)
		} else {
			result, err = app.RunEmailDeliveries(batchCtx, config, db, *limit, !*send)
		}
		cancel()
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "email batch failed (%s); inspect configuration and aggregate status\n", batchFailureCause(err))
			if !*watch {
				os.Exit(1)
			}
			// A watching worker backs off and tries again: a failed batch leaves
			// its rows leased or pending, and the next batch picks them up.
			failures++
			delay := retryDelay(failures)
			fmt.Fprintf(os.Stderr, "retrying in %s after %d consecutive failed batches\n", delay, failures)
			if !wait(ctx, delay) {
				return
			}
			continue
		}
		failures = 0
		if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
			os.Exit(1)
		}
		if !*watch {
			return
		}
		if !wait(ctx, 30*time.Second) {
			return
		}
	}
}

// wait sleeps for d and reports false when the worker is shutting down.
func wait(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// retryDelay doubles from 30 seconds per consecutive failed batch, up to 10 minutes.
func retryDelay(failures int) time.Duration {
	delay := 30 * time.Second
	for i := 1; i < failures && delay < 10*time.Minute; i++ {
		delay *= 2
	}
	return min(delay, 10*time.Minute)
}

var addressLike = regexp.MustCompile(`[^\s@<>"'(),;]+@[^\s@<>"'(),;]+`)

// batchFailureCause names why a batch failed without printing a recipient
// address or URL credentials, should a future error ever carry one.
func batchFailureCause(err error) string {
	cause := addressLike.ReplaceAllString(err.Error(), "<redacted>")
	if len(cause) > 200 {
		cause = cause[:200] + "..."
	}
	return cause
}
