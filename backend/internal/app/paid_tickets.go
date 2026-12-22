package app

import (
	"context"
	"net/http"
	"slices"
	"strings"
)

const (
	paidTicketsOff = "paid tickets are not turned on for this workspace"
	// Guests cannot do anything about the organizer's account.
	ticketsNotOnSale = "tickets for this event are not on sale right now"
)

// maySellOnPlatformAccount reports whether a workspace may sell paid tickets on
// the operator's own Stripe account. Production allows only the listed
// workspaces, because the operator holds their money. Elsewhere an empty list
// allows every workspace.
func (c Config) maySellOnPlatformAccount(workspaceID string) bool {
	if len(c.PaidTicketWorkspaceIDs) == 0 {
		return !strings.EqualFold(strings.TrimSpace(c.AppEnv), "production")
	}
	return slices.Contains(c.PaidTicketWorkspaceIDs, workspaceID)
}

// paidTicketAccount returns the account that a workspace's new paid tickets are
// charged on, or "" for the platform's. It refuses a workspace that has neither.
//
// Once a workspace has had a ready account of its own, sales never go back to the
// platform's: the money would reach someone the organizer did not expect.
func (a *App) paidTicketAccount(ctx context.Context, q queryRower, workspaceID string) (string, error) {
	account, err := loadPaymentAccount(ctx, q, workspaceID, false)
	if err != nil {
		return "", err
	}
	if account.canSell() && a.canConnectPaymentAccounts() {
		return account.AccountID, nil
	}
	ownAccount, err := sellsOnOwnAccount(ctx, q, workspaceID)
	if err != nil {
		return "", err
	}
	switch {
	case ownAccount:
		return "", refuse(http.StatusConflict, "this workspace's Stripe account cannot take payments right now. An owner can check it on the workspace page.")
	case a.config.maySellOnPlatformAccount(workspaceID):
		return "", nil
	case !a.canConnectPaymentAccounts():
		return "", refuse(http.StatusConflict, paidTicketsOff)
	default:
		return "", refuse(http.StatusConflict, "to sell paid tickets, an owner has to connect a Stripe account on the workspace page and finish its setup")
	}
}

// checkPricingChange refuses a change that gives an event a price its workspace
// may not charge. An event that already has that price can still be edited;
// publishing and checkout refuse it.
func (a *App) checkPricingChange(ctx context.Context, q queryRower, before, next eventRow) error {
	if next.PricingMode == "free" || samePricing(before, next) {
		return nil
	}
	_, err := a.paidTicketAccount(ctx, q, next.WorkspaceID)
	return err
}
