import { describe, expect, it } from 'vitest';

import {
	buildTicketWalletSnapshot,
	doorCheckInButtonLabel,
	formatTicketCode,
	ticketJourneyArrivalNotes,
	ticketJourneyDisplayName,
	ticketJourneyDoorBadge,
	ticketJourneySavedTicketStatus,
	ticketJourneyShowsCode,
	ticketJourneyTicketBadge,
	ticketLookupInput,
	ticketOfflineNote,
	ticketState,
	ticketWalletEmptyCopy,
} from './ticketJourney';

describe('ticketJourney', () => {
	it('formats ticket codes and display names', () => {
		expect(formatTicketCode('ABCDEFGH')).toBe('ABCD EFGH');
		expect(ticketJourneyDisplayName({ displayName: null, email: 'guest@example.test' })).toBe('guest@example.test');
	});

	it('builds wallet snapshots with savedAt', () => {
		expect(buildTicketWalletSnapshot({ code: 'ABC', email: 'guest@example.test', displayName: 'Guest', status: 'reserved', paymentStatus: 'paid' }, '2026-06-18T00:00:00.000Z')).toEqual({
			code: 'ABC',
			email: 'guest@example.test',
			displayName: 'Guest',
			status: 'reserved',
			paymentStatus: 'paid',
			savedAt: '2026-06-18T00:00:00.000Z',
		});
	});

	it.each([
		['reserved', 'free', 'ready', 'Admit one'],
		['reserved', 'paid', 'ready', 'Admit one'],
		['checked_in', 'paid', 'checked_in', 'Checked in'],
		['reserved', 'pending', 'pending', 'Payment pending'],
		['reserved', 'cancelled', 'cancelled', 'Cancelled or expired'],
		['checked_in', 'cancelled', 'cancelled', 'Cancelled or expired'],
		['reserved', 'refunded', 'refunded', 'Refunded'],
		['checked_in', 'refunded', 'refunded', 'Refunded'],
		['reserved', 'held', 'unknown', 'Not confirmed'],
		['transferred', 'paid', 'unknown', 'Not confirmed'],
	])('names a %s ticket with %s payment as %s', (status, paymentStatus, state, badge) => {
		const ticket = { status, paymentStatus };
		expect(ticketState(ticket)).toBe(state);
		expect(ticketJourneyTicketBadge(ticket)).toBe(badge);
		expect(ticketJourneyArrivalNotes(ticket).includes('Show this QR code')).toBe(state === 'ready');
		expect(ticketJourneyShowsCode(ticket)).toBe(state === 'ready' || state === 'checked_in');
	});

	it('sends a guest whose card did not take the refund to the organizer', () => {
		const ticket = { status: 'reserved', paymentStatus: 'refunded', refundFailed: true };
		expect(ticketJourneyTicketBadge(ticket)).toBe('Refund failed');
		expect(ticketJourneyShowsCode(ticket)).toBe(false);
		expect(ticketJourneyArrivalNotes(ticket)).toContain('pay you back another way');
	});

	it('says that the organizer, not Stripe, paid a guest back', () => {
		const ticket = { status: 'reserved', paymentStatus: 'refunded', refundFailed: false, paidBackOutside: true };
		expect(ticketJourneyTicketBadge(ticket)).toBe('Paid back');
		expect(ticketJourneyShowsCode(ticket)).toBe(false);
		expect(ticketJourneyArrivalNotes(ticket)).toContain('but not to your card');
	});

	it.each([
		['reserved', 'paid', 'show_cancelled', 'Show cancelled'],
		['checked_in', 'free', 'show_cancelled', 'Show cancelled'],
		['reserved', 'refunded', 'refunded', 'Refunded'],
	])('admits nobody with a %s ticket and %s payment to a cancelled show', (status, paymentStatus, state, badge) => {
		const ticket = { status, paymentStatus, eventCancelled: true };
		expect(ticketState(ticket)).toBe(state);
		expect(ticketJourneyTicketBadge(ticket)).toBe(badge);
		expect(ticketJourneyShowsCode(ticket)).toBe(false);
		expect(ticketJourneyArrivalNotes(ticket)).toContain('no longer gives entry');
	});

	it.each([
		['reserved', 'paid', 'show_postponed', 'Show postponed', true],
		['reserved', 'pending', 'pending', 'Payment pending', false],
		['reserved', 'refunded', 'refunded', 'Refunded', false],
	])('keeps the code of a %s ticket with %s payment to a postponed show', (status, paymentStatus, state, badge, code) => {
		const ticket = { status, paymentStatus, eventPostponed: true };
		expect(ticketState(ticket)).toBe(state);
		expect(ticketJourneyTicketBadge(ticket)).toBe(badge);
		expect(ticketJourneyShowsCode(ticket)).toBe(code);
		expect(ticketJourneyArrivalNotes(ticket).includes('it gives entry on the new date')).toBe(code);
	});

	it('labels saved tickets by their real state', () => {
		expect(ticketJourneySavedTicketStatus({ status: 'reserved', paymentStatus: 'pending' })).toBe('payment pending');
		expect(ticketJourneySavedTicketStatus({ status: 'reserved', paymentStatus: 'cancelled' })).toBe('cancelled or expired');
		expect(ticketJourneySavedTicketStatus({ status: 'reserved', paymentStatus: 'free' })).toBe('reserved');
	});

	it('says ready at the door only for a ticket the server would admit', () => {
		expect(ticketJourneyDoorBadge({ status: 'reserved', admissionEligible: true })).toBe('Ready');
		expect(ticketJourneyDoorBadge({ status: 'reserved', admissionEligible: false })).toBe('Not eligible');
		expect(ticketJourneyDoorBadge({ status: 'checked_in', admissionEligible: true })).toBe('Checked in');
		expect(ticketJourneyDoorBadge({ status: 'transferred', admissionEligible: true })).toBe('Not eligible');
		expect(ticketJourneyDoorBadge({ status: 'checked_in', admissionEligible: true, alreadyCheckedIn: true })).toBe('Already checked in');
		// Refunded, or its show cancelled, after the guest came in.
		expect(ticketJourneyDoorBadge({ status: 'checked_in', admissionEligible: false })).toBe('Not eligible');
	});

	it('says what the page shows without a connection', () => {
		expect(ticketOfflineNote(false)).toContain('not saved on this phone');
		expect(ticketOfflineNote(true)).toBe('Subcult OS did not answer, so this can be out of date.');
		expect(ticketOfflineNote(true, '2026-06-18T00:00:00.000Z')).toMatch(/out of date\. This phone saved it on .*2026/);
	});

	it('normalizes lookup input without changing internal spaces', () => {
		expect(ticketLookupInput('  AB CD-123  ')).toBe('AB CD-123');
	});

	it('labels door check-in and wallet empty states', () => {
		expect(doorCheckInButtonLabel(true, false)).toBe('Checking in…');
		expect(doorCheckInButtonLabel(false, true)).toBe('Checked in');
		expect(doorCheckInButtonLabel(false, false)).toBe('Check in');
		expect(ticketWalletEmptyCopy(true)).toBe('No saved tickets yet');
		expect(ticketWalletEmptyCopy(false)).toBe('Loading saved tickets…');
	});
});
