package app

import (
	"net/http"
	"slices"
	"strings"
)

const paidTicketsOff = "paid tickets are not turned on for this workspace"

// maySellPaidTickets reports whether a workspace may sell paid tickets. All
// sales go to the operator's own Stripe account, so production allows only the
// listed workspaces. Elsewhere an empty list allows every workspace.
func (c Config) maySellPaidTickets(workspaceID string) bool {
	if len(c.PaidTicketWorkspaceIDs) == 0 {
		return !strings.EqualFold(strings.TrimSpace(c.AppEnv), "production")
	}
	return slices.Contains(c.PaidTicketWorkspaceIDs, workspaceID)
}

// checkPricingChange refuses a change that gives an event a price its workspace
// may not charge. An event that already has that price can still be edited;
// publishing and checkout refuse it.
func (a *App) checkPricingChange(before, next eventRow) error {
	if next.PricingMode == "free" || samePricing(before, next) || a.config.maySellPaidTickets(next.WorkspaceID) {
		return nil
	}
	return refuse(http.StatusConflict, paidTicketsOff)
}
