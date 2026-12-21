// Package worker runs the operator commands that process bounded batches. It
// owns start-up, stop signals, the watch loop and the delay after a failure.
// Each command keeps its own claim and retry rules for the rows it handles.
package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"regexp"
	"syscall"
	"time"

	"git.subcult.tv/PatrickFanella/subcult-os/internal/app"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	firstRetryDelay = 30 * time.Second
	maxRetryDelay   = 10 * time.Minute
)

type Options struct {
	// Name starts every message, for example "email".
	Name string
	// Watch repeats batches until a stop signal, Interval apart.
	Watch    bool
	Interval time.Duration
	// BatchTimeout bounds one batch. Zero means the batch sets its own limits.
	BatchTimeout time.Duration
	// ShowCause prints a failed batch's error after redaction. Leave it off for
	// a command whose errors may describe private rows.
	ShowCause bool
}

// Batch processes one bounded batch and returns its report, which is printed as
// JSON. An error matching app.ErrWorkerConfig ends the command at once.
type Batch func(ctx context.Context, config app.Config, db *pgxpool.Pool) (any, error)

// Main loads the configuration, opens the database, runs the batches and exits
// non-zero if they fail.
func Main(options Options, batch Batch) {
	os.Exit(start(options, batch))
}

func start(options Options, batch Batch) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	config := app.LoadConfig()
	if err := config.Validate(); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %s\n", options.Name, redact(err))
		return 1
	}
	if config.DatabaseURL == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL is required")
		return 1
	}
	db, err := app.OpenDB(ctx, config.DatabaseURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s database unavailable\n", options.Name)
		return 1
	}
	defer db.Close()
	return run(ctx, options, os.Stdout, os.Stderr, func(ctx context.Context) (any, error) {
		return batch(ctx, config, db)
	})
}

func run(ctx context.Context, options Options, stdout, stderr io.Writer, batch func(context.Context) (any, error)) int {
	failures := 0
	for {
		report, err := runBatch(ctx, options.BatchTimeout, batch)
		if ctx.Err() != nil {
			return 0
		}
		switch {
		case errors.Is(err, app.ErrWorkerConfig):
			_, _ = fmt.Fprintf(stderr, "%s: %s\n", options.Name, redact(err))
			return 1
		case err != nil:
			cause := ""
			if options.ShowCause {
				cause = " (" + truncate(redact(err)) + ")"
			}
			_, _ = fmt.Fprintf(stderr, "%s batch failed%s; inspect configuration and queue status\n", options.Name, cause)
			if !options.Watch {
				return 1
			}
			// A failed batch leaves its rows leased or pending, so a later batch
			// picks them up.
			failures++
			delay := retryDelay(failures)
			_, _ = fmt.Fprintf(stderr, "retrying in %s after %d consecutive failed batches\n", delay, failures)
			if !wait(ctx, delay) {
				return 0
			}
			continue
		}
		failures = 0
		if err := json.NewEncoder(stdout).Encode(report); err != nil {
			return 1
		}
		if !options.Watch || !wait(ctx, options.Interval) {
			return 0
		}
	}
}

func runBatch(ctx context.Context, timeout time.Duration, batch func(context.Context) (any, error)) (any, error) {
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	return batch(ctx)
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

// retryDelay doubles for each consecutive failed batch.
func retryDelay(failures int) time.Duration {
	delay := firstRetryDelay
	for i := 1; i < failures && delay < maxRetryDelay; i++ {
		delay *= 2
	}
	return min(delay, maxRetryDelay)
}

var addressLike = regexp.MustCompile(`[^\s@<>"'(),;]+@[^\s@<>"'(),;]+`)

// redact names why something failed without a recipient address or URL
// credentials, should an error ever carry one.
func redact(err error) string {
	return addressLike.ReplaceAllString(err.Error(), "<redacted>")
}

func truncate(cause string) string {
	if len(cause) > 200 {
		return cause[:200] + "..."
	}
	return cause
}
