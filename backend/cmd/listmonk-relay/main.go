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

// listmonk-relay sends due listmonk announcement deliveries through the
// configured listmonk. It refuses to run unless LISTMONK_URL,
// LISTMONK_API_USER and LISTMONK_API_TOKEN are set and MAIL_DELIVERY_ENABLED
// is true. See docs/development/listmonk-relay.md.
func main() {
	watch := flag.Bool("watch", false, "repeat bounded batches every 30 seconds")
	limit := flag.Int("limit", 10, "maximum deliveries per batch (1-100)")
	flag.Parse()
	if flag.NArg() != 0 || *limit < 1 || *limit > 100 {
		fmt.Fprintln(os.Stderr, "usage: listmonk-relay [-watch] [-limit 1..100]")
		os.Exit(2)
	}
	worker.Main(worker.Options{
		// No batch timeout: each delivery has its own deadline inside the relay, so
		// a slow batch never cuts a /api/tx call short.
		Name: "listmonk relay", Watch: *watch, Interval: 30 * time.Second,
	}, func(ctx context.Context, config app.Config, db *pgxpool.Pool) (any, error) {
		return app.RunListmonkRelay(ctx, config, db, *limit, nil)
	})
}
