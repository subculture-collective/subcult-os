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

func main() {
	status := flag.Bool("status", false, "show aggregate queue counts without sending requests")
	limit := flag.Int("limit", 10, "maximum attempts in this batch (1-100)")
	watch := flag.Bool("watch", false, "process bounded batches every 30 seconds until stopped")
	flag.Parse()
	if flag.NArg() != 0 || *limit < 1 || *limit > 100 || (*watch && *status) {
		fmt.Fprintln(os.Stderr, "usage: atproto-revoke [-status | -watch] [-limit 1..100]")
		os.Exit(2)
	}
	worker.Main(worker.Options{
		Name: "revocation", Watch: *watch, Interval: 30 * time.Second, BatchTimeout: time.Duration(*limit)*45*time.Second + 30*time.Second,
	}, func(ctx context.Context, config app.Config, db *pgxpool.Pool) (any, error) {
		return app.RunATProtoRevocations(ctx, config, db, *limit, *status)
	})
}
