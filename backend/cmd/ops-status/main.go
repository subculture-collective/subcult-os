package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"git.subcult.tv/PatrickFanella/subcult-os/internal/app"
	"git.subcult.tv/PatrickFanella/subcult-os/internal/worker"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ops-status prints what is stuck, as counts and times. It only reads, and exits
// with 1 only when it cannot tell. See docs/runbooks/operator-alerts.md.
func main() {
	if len(os.Args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: ops-status")
		os.Exit(2)
	}
	worker.Main(worker.Options{Name: "operator status", BatchTimeout: 20 * time.Second, ShowCause: true},
		func(ctx context.Context, config app.Config, db *pgxpool.Pool) (any, error) {
			return app.RunOperatorStatus(ctx, config, db)
		})
}
