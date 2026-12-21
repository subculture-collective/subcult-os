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

// identity-rekey re-encrypts every IDENTITY_PROTECTION_KEY-protected row
// (verified emails, AT OAuth session and revocation payloads) from
// IDENTITY_PROTECTION_KEY_PREVIOUS to IDENTITY_PROTECTION_KEY. It is an
// explicit operator command, independent of whether the API is serving
// traffic, and prints aggregate counts only -- never an email, ciphertext,
// DID or session identifier.
func main() {
	status := flag.Bool("status", false, "show aggregate row counts without decrypting or rewriting anything")
	limit := flag.Int("limit", 500, "maximum rows per table in this batch (1-1000)")
	watch := flag.Bool("watch", false, "process bounded batches every 10 seconds until stopped")
	flag.Parse()
	if flag.NArg() != 0 || *limit < 1 || *limit > 1000 || (*watch && *status) {
		fmt.Fprintln(os.Stderr, "usage: identity-rekey [-status | -watch] [-limit 1..1000]")
		os.Exit(2)
	}
	worker.Main(worker.Options{
		Name: "identity rekey", Watch: *watch, Interval: 10 * time.Second, BatchTimeout: 2 * time.Minute,
	}, func(ctx context.Context, config app.Config, db *pgxpool.Pool) (any, error) {
		return app.RunIdentityRekey(ctx, config, db, *limit, *status)
	})
}
