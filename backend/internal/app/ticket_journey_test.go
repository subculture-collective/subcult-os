package app

import "testing"

func TestTicketJourneyCapacityAndAvailability(t *testing.T) {
	tests := []struct {
		name          string
		ticketAlloc   int
		reserved      int
		wantRemaining int
		wantFull      bool
	}{
		{name: "open free event", ticketAlloc: 3, reserved: 1, wantRemaining: 2, wantFull: false},
		{name: "sold out event", ticketAlloc: 1, reserved: 2, wantRemaining: 0, wantFull: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ticketJourneyCapacity(tt.ticketAlloc, tt.reserved); got != tt.wantRemaining {
				t.Fatalf("remaining tickets = %d, want %d", got, tt.wantRemaining)
			}
			if got := ticketJourneyIsFull(tt.ticketAlloc, tt.reserved); got != tt.wantFull {
				t.Fatalf("is full = %v, want %v", got, tt.wantFull)
			}
		})
	}
}

func TestTicketJourneyDoorCheckInRules(t *testing.T) {
	if !ticketJourneyCanCheckIn("free") || !ticketJourneyCanCheckIn("paid") {
		t.Fatal("expected free and paid tickets to be eligible for check-in")
	}
	if ticketJourneyCanCheckIn("pending") || ticketJourneyCanCheckIn("cancelled") {
		t.Fatal("expected pending and cancelled tickets to be ineligible for check-in")
	}
	if !ticketJourneyIsCheckedIn("checked_in") || ticketJourneyIsCheckedIn("reserved") {
		t.Fatal("unexpected checked-in state detection")
	}
	if !ticketJourneyIsPaymentPending("pending") || ticketJourneyIsPaymentPending("paid") {
		t.Fatal("unexpected payment pending detection")
	}
}
