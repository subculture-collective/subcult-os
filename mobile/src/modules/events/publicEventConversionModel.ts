import type { PublicEventDTO } from '@/api/types';

export type PublicEventConversionState = {
	status: PublicEventDTO['status'];
	pricingMode: PublicEventDTO['pricingMode'];
	isFull: PublicEventDTO['isFull'];
	remainingTickets: PublicEventDTO['remainingTickets'];
};

export function publicEventPrimaryActionLabel(event: PublicEventConversionState, reserving = false) {
	if (event.status === 'cancelled') return 'Cancelled';
	if (event.status === 'postponed') return 'Postponed';
	if (event.status === 'over') return 'Show is over';
	if (event.isFull) return 'Sold out';
	if (reserving) return 'Reserving…';
	return event.pricingMode === 'fixed' ? 'Buy ticket' : 'Reserve free ticket';
}

export function publicEventStickyCtaHint(event: PublicEventConversionState, priceLabel: string) {
	if (event.status === 'cancelled') return 'This show is cancelled.';
	if (event.status === 'postponed') return 'This show has no new date yet.';
	if (event.status === 'over') return 'Tickets are no longer on sale.';
	if (event.isFull) return 'No tickets remain for this event.';
	if (event.pricingMode === 'fixed') return `${priceLabel} · secure checkout`;
	return `${event.remainingTickets} ${event.remainingTickets === 1 ? 'spot' : 'spots'} left`;
}
