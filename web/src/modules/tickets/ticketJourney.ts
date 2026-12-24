import type { DoorTicketDTO, TicketDTO } from '../../domain';

export function ticketJourneyDisplayName(ticket: Pick<TicketDTO, 'displayName' | 'email'>) {
	return ticket.displayName ?? ticket.email;
}

export function formatTicketCode(code: string) {
	const chunks: string[] = [];
	for (let index = 0; index < code.length; index += 4) {
		chunks.push(code.slice(index, index + 4));
	}
	return chunks.join(' ');
}

export function ticketJourneyStatusLabel(status: TicketDTO['status']) {
	return status === 'checked_in' ? 'Checked in' : 'Reserved';
}

export function ticketJourneyStatusTone(status: TicketDTO['status']) {
	return status === 'checked_in'
		? 'border-status-success/30 bg-status-surface-success text-status-success'
		: 'border-status-warning/30 bg-status-surface-warning text-status-warning';
}

type AdmissionTicket = Pick<TicketDTO, 'status' | 'paymentStatus'> & Partial<Pick<TicketDTO, 'eventCancelled' | 'eventPostponed'>>;

export function ticketPaymentAllowsAdmission(paymentStatus: TicketDTO['paymentStatus']) {
	return paymentStatus === 'free' || paymentStatus === 'paid';
}

/** The payment ended, so no later payment makes this ticket valid. */
export function ticketPaymentEnded(paymentStatus: TicketDTO['paymentStatus']) {
	return paymentStatus === 'cancelled' || paymentStatus === 'refunded';
}

export function ticketJourneyStatusBadge(ticket: AdmissionTicket) {
	if (ticket.eventCancelled) return 'Show cancelled';
	if (ticketPaymentEnded(ticket.paymentStatus)) return 'Not valid for entry';
	if (!ticketPaymentAllowsAdmission(ticket.paymentStatus)) return 'Not ready for entry';
	if (ticket.eventPostponed) return 'Show postponed';
	return ticket.status === 'checked_in' ? 'Already checked in' : 'Bring to door';
}

/** Only a check-in made just now is good news. A used ticket that turns up again may be a copy. */
export function ticketJourneyDoorState(ticket: Pick<DoorTicketDTO, 'refusal' | 'status' | 'alreadyCheckedIn'>) {
	if (ticket.refusal) return { label: 'Do not admit', tone: 'danger' } as const;
	if (ticket.alreadyCheckedIn) return { label: 'Already checked in', tone: 'warning' } as const;
	if (ticket.status === 'checked_in') return { label: 'Checked in', tone: 'success' } as const;
	return { label: 'Reserved', tone: 'neutral' } as const;
}

export function ticketJourneyStatusCopy(ticket: AdmissionTicket, checkedInAt: string) {
	if (ticket.eventCancelled) return 'The show is cancelled. This ticket no longer gets you in.';
	if (ticketPaymentEnded(ticket.paymentStatus)) return 'This ticket no longer gets you in.';
	if (!ticketPaymentAllowsAdmission(ticket.paymentStatus)) return 'Payment is not confirmed. This ticket is not ready for entry.';
	if (ticket.eventPostponed) return 'Reserved. The show is postponed, and this ticket stays valid for the new date.';
	return ticket.status === 'checked_in'
		? `Checked in at ${checkedInAt}`
		: 'Reserved and ready. Show the code below at the door.';
}

export function ticketJourneyDoorStatusCopy(status: TicketDTO['status'], checkedInAt: string) {
	return status === 'checked_in' ? `Checked in at ${checkedInAt}` : 'Awaiting check-in';
}

export function doorCheckInButtonLabel(checkingIn: boolean, checkedIn: boolean) {
	if (checkingIn) {
		return 'Checking in…';
	}

	return checkedIn ? 'Checked in' : 'Check in';
}

export function ticketJourneyCodeCopy(ticket: AdmissionTicket) {
	if (ticket.eventCancelled || ticketPaymentEnded(ticket.paymentStatus)) return 'Keep this code in case the organizer asks for it.';
	if (!ticketPaymentAllowsAdmission(ticket.paymentStatus)) return 'Keep this code for support. It does not bypass payment requirements.';
	return ticket.status === 'checked_in'
		? 'This reservation has already been scanned.'
		: 'This code is what the door team needs to check you in.';
}

const refundNotReceived = 'The refund did not reach your card. Ask the organizer to pay you back another way.';
const paidBackOutside = 'The organizer says they paid you back, but not to your card. If you do not have the money, contact them.';

/** What a cancelled show means for this guest's money. */
export function cancelledShowPaymentCopy(ticket: Pick<TicketDTO, 'paymentStatus' | 'refundFailed' | 'paidBackOutside'>) {
	if (ticket.refundFailed) return refundNotReceived;
	if (ticket.paidBackOutside) return paidBackOutside;
	if (ticket.paymentStatus === 'paid') return 'Your payment has not been refunded yet.';
	return ticket.paymentStatus === 'refunded' ? 'Your payment has been refunded.' : '';
}

export function ticketJourneyPaymentLabel(ticket: Pick<TicketDTO, 'paymentStatus' | 'amountCents' | 'refundFailed' | 'paidBackOutside'>) {
	if (ticket.refundFailed) return 'Refund failed';
	if (ticket.paidBackOutside) return 'Paid back by the organizer';
	switch (ticket.paymentStatus) {
		case 'free':
			return 'Free ticket';
		case 'pending':
			return 'Payment pending';
		case 'paid':
			return 'Paid ticket';
		case 'cancelled':
			return ticket.amountCents ? 'Payment cancelled' : 'Ticket cancelled';
		case 'refunded':
			return 'Payment refunded';
		default:
			return 'Payment unavailable';
	}
}

export function ticketJourneyPaymentTone(paymentStatus: TicketDTO['paymentStatus']) {
	switch (paymentStatus) {
		case 'free':
		case 'paid':
			return 'border-status-success/30 bg-status-surface-success text-status-success';
		case 'pending':
			return 'border-status-warning/30 bg-status-surface-warning text-status-warning';
		case 'cancelled':
		case 'refunded':
			return 'border-status-danger/30 bg-status-surface-danger text-status-danger';
		default:
			return 'border-status-warning/30 bg-status-surface-warning text-status-warning';
	}
}

export function ticketJourneyPaymentBadge(ticket: Pick<TicketDTO, 'paymentStatus' | 'amountCents' | 'currency'>) {
	switch (ticket.paymentStatus) {
		case 'paid':
			return new Intl.NumberFormat([], { style: 'currency', currency: ticket.currency.toUpperCase() }).format(ticket.amountCents / 100);
		case 'pending':
			return 'Checkout open';
		case 'cancelled':
		case 'refunded':
			return 'Not valid for entry';
		case 'free':
			return 'No payment';
		default:
			return 'Unverified';
	}
}

export function ticketJourneyPaymentSummary(ticket: Pick<TicketDTO, 'paymentStatus' | 'amountCents' | 'currency' | 'refundFailed' | 'paidBackOutside'>) {
	if (ticket.refundFailed) return `${refundNotReceived} This ticket is not valid for entry.`;
	if (ticket.paidBackOutside) return `${paidBackOutside} This ticket is not valid for entry.`;
	switch (ticket.paymentStatus) {
		case 'free':
			return 'No payment needed. This is a free reservation.';
		case 'paid':
			return `Paid ${new Intl.NumberFormat([], { style: 'currency', currency: ticket.currency.toUpperCase() }).format(ticket.amountCents / 100)}.`;
		case 'pending':
			return 'Checkout may still be processing. This ticket is not final until payment completes.';
		case 'cancelled':
			return `${ticket.amountCents ? 'Payment was cancelled.' : 'The organizer cancelled this ticket.'} This ticket is not valid for entry. Contact the organizer if you need help.`;
		case 'refunded':
			return 'Your payment was refunded. This ticket is no longer valid for entry. Contact the organizer if you need help.';
		default:
			return 'Payment status is unavailable. Refresh before relying on this ticket for entry.';
	}
}
