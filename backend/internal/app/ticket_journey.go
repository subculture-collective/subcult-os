package app

import "strings"

func ticketJourneyCapacity(ticketAllocation, reservedCount int) int {
	remaining := ticketAllocation - reservedCount
	if remaining < 0 {
		return 0
	}
	return remaining
}

func ticketJourneyIsFull(ticketAllocation, reservedCount int) bool {
	return ticketJourneyCapacity(ticketAllocation, reservedCount) == 0
}

func ticketJourneyCanCheckIn(paymentStatus string) bool {
	switch strings.ToLower(strings.TrimSpace(paymentStatus)) {
	case "free", "paid":
		return true
	default:
		return false
	}
}

func ticketJourneyIsPaymentPending(paymentStatus string) bool {
	return strings.EqualFold(strings.TrimSpace(paymentStatus), "pending")
}

func ticketJourneyIsCheckedIn(status string) bool {
	return strings.EqualFold(strings.TrimSpace(status), "checked_in")
}
