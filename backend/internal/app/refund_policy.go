package app

import (
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"
)

// refundRules are the same for every paid event, so that guests know what they buy.
// A ticket keeps the policy it was sold under, so a change here affects later sales only.
const refundRules = "If the show is cancelled, the organizer refunds you in full. " +
	"If its date or venue changes, your ticket stays valid, or you can ask for a full refund before the show starts. " +
	"In any other case the organizer decides."

const maxRefundNoteLength = 500

// refundPolicy is what a guest reads before paying for this event, or "" if it is free.
// Stripe shows at most 1200 characters of it beside its Pay button.
func (row eventRow) refundPolicy() string {
	if row.PricingMode == "free" {
		return ""
	}
	if row.RefundNote == "" {
		return refundRules
	}
	return refundRules + "\n\nFrom the organizer: " + row.RefundNote
}

// cleanRefundNote checks what the organizer adds to the rules. A free event has no note.
func cleanRefundNote(pricingMode, note string) (string, error) {
	if pricingMode == "free" {
		return "", nil
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > maxRefundNoteLength {
		return "", refuse(http.StatusBadRequest, fmt.Sprintf("refundNote must be %d characters or fewer", maxRefundNoteLength))
	}
	return note, nil
}
