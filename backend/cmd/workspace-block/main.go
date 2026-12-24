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

// workspace-block takes every public page of a workspace down and stops it from writing to
// new people, or lifts that. The workspace can read the reason. See
// docs/runbooks/reported-pages.md.
func main() {
	workspace := flag.String("workspace", "", "the ID of the workspace")
	event := flag.String("event", "", "instead of -workspace: the public address or the ID of one of its events")
	reason := flag.String("reason", "", "block the workspace; its members read this text")
	lift := flag.Bool("lift", false, "lift the block")
	flag.Parse()
	block := strings.TrimSpace(*reason) != ""
	byID, byEvent := strings.TrimSpace(*workspace) != "", strings.TrimSpace(*event) != ""
	if flag.NArg() != 0 || byID == byEvent || block == *lift {
		fmt.Fprintln(os.Stderr, "usage: workspace-block (-workspace ID | -event ADDRESS_OR_ID) (-reason TEXT | -lift)")
		os.Exit(2)
	}
	worker.Main(worker.Options{Name: "workspace block", BatchTimeout: 20 * time.Second, ShowCause: true},
		func(ctx context.Context, _ app.Config, db *pgxpool.Pool) (any, error) {
			return app.RunWorkspaceBlock(ctx, db, strings.TrimSpace(*workspace), strings.TrimSpace(*event), *reason)
		})
}
