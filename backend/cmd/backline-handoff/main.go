package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"git.subcult.tv/PatrickFanella/subcult-os/internal/app"
	"git.subcult.tv/PatrickFanella/subcult-os/internal/worker"
	"github.com/jackc/pgx/v5/pgxpool"
)

// backline-handoff delivers approved announcement handoffs to the configured
// Backline receiver. It refuses to run unless BACKLINE_HANDOFF_URL and
// BACKLINE_HANDOFF_SECRET are both set. See docs/development/backline-handoff.md.
func main() {
	watch := flag.Bool("watch", false, "repeat bounded batches every 30 seconds")
	limit := flag.Int("limit", 10, "maximum handoffs per batch (1-100)")
	flag.Parse()
	if flag.NArg() != 0 || *limit < 1 || *limit > 100 {
		fmt.Fprintln(os.Stderr, "usage: backline-handoff [-watch] [-limit 1..100]")
		os.Exit(2)
	}
	worker.Main(worker.Options{
		Name: "backline handoff", Watch: *watch, Interval: 30 * time.Second, BatchTimeout: time.Duration(*limit)*20*time.Second + 30*time.Second,
	}, func(ctx context.Context, config app.Config, db *pgxpool.Pool) (any, error) {
		return app.RunBacklineHandoffs(ctx, config, db, *limit, nil)
	})
}
