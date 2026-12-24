package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"git.subcult.tv/PatrickFanella/subcult-os/internal/app"
	"git.subcult.tv/PatrickFanella/subcult-os/internal/worker"
	"github.com/jackc/pgx/v5/pgxpool"
)

// event-hide takes the public page of one event down, or puts it back. The
// workspace can read the reason. See docs/runbooks/reported-pages.md.
func main() {
	event := flag.String("event", "", "the public address or the ID of the event")
	reason := flag.String("reason", "", "hide the page; the workspace reads this text on its event page")
	show := flag.Bool("show", false, "show the page again")
	flag.Parse()
	hide := strings.TrimSpace(*reason) != ""
	if flag.NArg() != 0 || strings.TrimSpace(*event) == "" || hide == *show {
		fmt.Fprintln(os.Stderr, "usage: event-hide -event ADDRESS_OR_ID (-reason TEXT | -show)")
		os.Exit(2)
	}
	worker.Main(worker.Options{Name: "event hide", BatchTimeout: 20 * time.Second, ShowCause: true},
		func(ctx context.Context, _ app.Config, db *pgxpool.Pool) (any, error) {
			return app.RunEventHide(ctx, db, *event, *reason)
		})
}
