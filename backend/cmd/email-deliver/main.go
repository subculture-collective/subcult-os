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
	send := flag.Bool("send", false, "explicitly send eligible transactional/announcement messages; default is aggregate status only")
	announce := flag.Bool("announce", false, "claim due scheduled announcements and enqueue their recipient email_outbox rows; does not contact the mail provider")
	watch := flag.Bool("watch", false, "repeat bounded batches, every 5 seconds with -send and every 30 with -announce")
	limit := flag.Int("limit", 10, "maximum attempts (or, with -announce, announcements) per batch (1-100)")
	flag.Parse()
	if flag.NArg() != 0 || *limit < 1 || *limit > 100 || (*watch && !*send && !*announce) || (*send && *announce) {
		fmt.Fprintln(os.Stderr, "usage: email-deliver [-send [-watch]] [-announce [-watch]] [-limit 1..100]")
		os.Exit(2)
	}
	// Somebody who signs up waits for the email, so sending pauses only briefly.
	interval := 5 * time.Second
	if *announce {
		interval = 30 * time.Second
	}
	worker.Main(worker.Options{
		Name: "email", Watch: *watch, Interval: interval, BatchTimeout: time.Duration(*limit)*15*time.Second + 30*time.Second, ShowCause: true,
	}, func(ctx context.Context, config app.Config, db *pgxpool.Pool) (any, error) {
		if *announce {
			return app.RunAnnouncementDispatch(ctx, config, db, *limit)
		}
		return app.RunEmailDeliveries(ctx, config, db, *limit, !*send)
	})
}
