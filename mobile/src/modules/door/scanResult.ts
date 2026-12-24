import type { DoorTicketDTO } from '@/api/types';
import { formatShowTime } from '@/modules/showTime/showTime';

/** What the person at the door has to know. Only "admitted" lets somebody in. */
export interface ScanResult {
	kind: 'admitted' | 'used' | 'refused' | 'unchecked';
	title: string;
	detail: string;
}

/** The answer to a check-in. The server also answers normally for a ticket that was used before. */
export function scanResult(ticket: DoorTicketDTO): ScanResult {
	const guest = ticket.displayName ?? 'Guest';
	if (ticket.refusal || !ticket.admissionEligible || ticket.status !== 'checked_in') {
		return { kind: 'refused', title: 'Do not admit', detail: ticket.refusal ?? 'This ticket does not give entry.' };
	}
	if (ticket.alreadyCheckedIn) {
		const when = ticket.checkedInAt ? ` on ${formatShowTime(ticket.checkedInAt, null)}` : '';
		return { kind: 'used', title: 'Already used', detail: `${guest} came in with this ticket${when}.` };
	}
	return { kind: 'admitted', title: 'Admitted', detail: guest };
}

/**
 * Whether the camera still sees the ticket that was just checked. Its guest often holds the
 * phone up a little longer, and that is not a second scan.
 */
export function stillInView(checked: { code: string; seenAt: number }, code: string, now: number) {
	return checked.code === code && now - checked.seenAt < 1500;
}

/**
 * A check-in that failed. Only an answer about the ticket itself refuses the guest. Without
 * one, for example when the phone is offline, nobody knows whether the ticket is good.
 */
export function scanFailure(caught: unknown): ScanResult {
	const status = caught instanceof Error && 'status' in caught ? caught.status : null;
	if (status === 404) return { kind: 'refused', title: 'Do not admit', detail: 'No ticket has this code.' };
	if (status === 409) {
		const reason = (caught as Error).message;
		return { kind: 'refused', title: 'Do not admit', detail: reason === 'ticket not found for this event' ? 'This ticket is for another show.' : reason };
	}
	const detail = status === 401 || status === 403
		? 'This account cannot check in guests for this show. Sign in again, or ask the organizer.'
		: 'Subcult OS did not answer, so nobody knows whether this ticket is good. Try again.';
	return { kind: 'unchecked', title: 'Not checked', detail };
}
