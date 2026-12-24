import type { TicketShowDTO } from '@/api/types';
import { formatShowTime } from '@/modules/showTime/showTime';

export interface TicketWalletSnapshotInput {
	code: string;
	email: string;
	displayName: string | null;
	status: string;
	paymentStatus: string;
	/** Missing on tickets saved before shows could be cancelled. */
	eventCancelled?: boolean;
	/** The show has no date for now. Missing on tickets saved before. */
	eventPostponed?: boolean;
	/** The guest's card did not take the refund. Missing on tickets saved before. */
	refundFailed?: boolean;
	/** The organizer paid the guest back, but not through Stripe. Missing on tickets saved before. */
	paidBackOutside?: boolean;
	/** Missing on tickets saved before. */
	showTitle?: string;
	/** When and where, for a phone without reception. Missing on tickets saved before. */
	show?: Omit<TicketShowDTO, 'publicUrl'> | null;
	ticketUrl?: string;
	checkoutSessionId?: string;
}

export interface TicketWalletSnapshot extends TicketWalletSnapshotInput {
	savedAt: string;
}

export function buildTicketWalletSnapshot(input: TicketWalletSnapshotInput, savedAt = new Date().toISOString()): TicketWalletSnapshot {
	return {
		...input,
		savedAt,
	};
}

export function ticketJourneyDisplayName(ticket: Pick<TicketWalletSnapshotInput, 'displayName' | 'email'>) {
	return ticket.displayName ?? ticket.email;
}

export function formatTicketCode(code: string) {
	const chunks: string[] = [];
	for (let index = 0; index < code.length; index += 4) {
		chunks.push(code.slice(index, index + 4));
	}
	return chunks.join(' ');
}

type TicketStatus = Pick<TicketWalletSnapshotInput, 'status' | 'paymentStatus' | 'eventCancelled' | 'eventPostponed' | 'refundFailed' | 'paidBackOutside'>;

export type TicketState = 'ready' | 'checked_in' | 'pending' | 'cancelled' | 'refunded' | 'refund_failed' | 'paid_back' | 'show_cancelled' | 'show_postponed' | 'unknown';

// ticketState mirrors the server's admission rule: only free and paid tickets
// are admitted. A checkout that expires is also stored as cancelled, and a
// payment refunded in Stripe as refunded. Anything
// this version does not know is never shown as ready.
export function ticketState({ status, paymentStatus, eventCancelled, eventPostponed, refundFailed, paidBackOutside }: TicketStatus): TicketState {
	if (paymentStatus === 'cancelled') return 'cancelled';
	if (paymentStatus === 'refunded') return refundFailed ? 'refund_failed' : paidBackOutside ? 'paid_back' : 'refunded';
	if (eventCancelled) return 'show_cancelled';
	if (status === 'checked_in') return 'checked_in';
	if (paymentStatus === 'pending') return 'pending';
	if (status !== 'reserved' || (paymentStatus !== 'free' && paymentStatus !== 'paid')) return 'unknown';
	return eventPostponed ? 'show_postponed' : 'ready';
}

const badges: Record<TicketState, string> = {
	ready: 'Admit one',
	checked_in: 'Checked in',
	pending: 'Payment pending',
	cancelled: 'Cancelled or expired',
	refunded: 'Refunded',
	refund_failed: 'Refund failed',
	paid_back: 'Paid back',
	show_cancelled: 'Show cancelled',
	show_postponed: 'Show postponed',
	unknown: 'Not confirmed',
};

const tones = { ready: 'success', checked_in: 'success', pending: 'warning', cancelled: 'danger', refunded: 'danger', refund_failed: 'danger', paid_back: 'danger', show_cancelled: 'danger', show_postponed: 'warning', unknown: 'warning' } as const;

export function ticketJourneyTicketBadge(ticket: TicketStatus) {
	return badges[ticketState(ticket)];
}

export function ticketJourneyTone(ticket: TicketStatus) {
	return tones[ticketState(ticket)];
}

export function ticketJourneyShowsCode(ticket: TicketStatus) {
	const state = ticketState(ticket);
	// A saved ticket can still say postponed on the new date.
	return state === 'ready' || state === 'checked_in' || state === 'show_postponed';
}

const arrivalNotes: Record<TicketState, string> = {
	ready: 'Show this QR code or ticket code at the door. Staff scanners read the ticket code embedded in the QR pass.',
	checked_in: 'This ticket has already been used to enter.',
	pending: 'Payment is still pending. Refresh after checkout completes; the door will only accept paid/free tickets.',
	cancelled: 'This ticket was cancelled or its checkout expired, so it does not give entry. Reserve again, or ask the organizer.',
	refunded: 'Your payment was refunded, so this ticket no longer gives entry. Ask the organizer if you need help.',
	refund_failed: 'The refund did not reach your card, and this ticket no longer gives entry. Ask the organizer to pay you back another way.',
	paid_back: 'The organizer says they paid you back, but not to your card. If you do not have the money, contact them. This ticket no longer gives entry.',
	show_cancelled: 'The show is cancelled, so this ticket no longer gives entry. If you paid, the organizer handles your refund.',
	show_postponed: 'The show is postponed and has no new date yet. Keep this ticket: it gives entry on the new date. Refresh it to see whether there is one. If you paid and do not want to wait, ask the organizer for a full refund.',
	unknown: 'This app cannot confirm that the ticket gives entry. Refresh it, or ask the organizer.',
};

export function ticketJourneyArrivalNotes(ticket: TicketStatus) {
	return arrivalNotes[ticketState(ticket)];
}

export function ticketJourneySavedTicketStatus(ticket: TicketStatus) {
	const state = ticketState(ticket);
	return state === 'ready' ? 'reserved' : badges[state].toLowerCase();
}

// The door list gets the server's own decision instead of a payment status.
export function ticketJourneyDoorBadge(ticket: { status: string; admissionEligible: boolean; alreadyCheckedIn?: boolean }) {
	if (ticket.admissionEligible !== true) return 'Not eligible';
	if (ticket.status === 'checked_in') return ticket.alreadyCheckedIn ? 'Already checked in' : 'Checked in';
	return ticket.status === 'reserved' ? 'Ready' : 'Not eligible';
}

/** What the ticket page says when the server cannot be reached. */
export function ticketOfflineNote(shown: boolean, savedAt?: string) {
	if (!shown) return 'Subcult OS did not answer, and this ticket is not saved on this phone. Try again when you have a connection.';
	return `Subcult OS did not answer, so this can be out of date.${savedAt ? ` This phone saved it on ${formatShowTime(savedAt, null)}.` : ''}`;
}

export function ticketLookupInput(value: string) {
	return value.trim();
}

export function doorCheckInButtonLabel(checkingIn: boolean, checkedIn: boolean) {
	if (checkingIn) return 'Checking in…';
	if (checkedIn) return 'Checked in';
	return 'Check in';
}

export function ticketWalletEmptyCopy(hasLoaded: boolean) {
	return hasLoaded
		? 'No saved tickets yet'
		: 'Loading saved tickets…';
}
