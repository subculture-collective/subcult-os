import { describe, expect, it } from 'vitest';

import { publicEventPrimaryActionLabel, publicEventStickyCtaHint } from './publicEventConversionModel';

describe('publicEventConversionModel', () => {
	it('labels primary actions', () => {
		expect(publicEventPrimaryActionLabel({ status: 'published', pricingMode: 'free', isFull: false, remainingTickets: 2 })).toBe('Reserve free ticket');
		expect(publicEventPrimaryActionLabel({ status: 'published', pricingMode: 'fixed', isFull: false, remainingTickets: 2 })).toBe('Buy ticket');
		expect(publicEventPrimaryActionLabel({ status: 'published', pricingMode: 'free', isFull: true, remainingTickets: 0 })).toBe('Sold out');
		expect(publicEventPrimaryActionLabel({ status: 'published', pricingMode: 'fixed', isFull: true, remainingTickets: 0 }, true)).toBe('Sold out');
		expect(publicEventPrimaryActionLabel({ status: 'published', pricingMode: 'free', isFull: false, remainingTickets: 2 }, true)).toBe('Reserving…');
	});

	it('says that a show is cancelled, not sold out', () => {
		const event = { status: 'cancelled', pricingMode: 'fixed', isFull: true, remainingTickets: 0 } as const;
		expect(publicEventPrimaryActionLabel(event)).toBe('Cancelled');
		expect(publicEventStickyCtaHint(event, '$18.00')).toBe('This show is cancelled.');
	});

	it('says that a show is postponed, not sold out', () => {
		const event = { status: 'postponed', pricingMode: 'free', isFull: true, remainingTickets: 0 } as const;
		expect(publicEventPrimaryActionLabel(event)).toBe('Postponed');
		expect(publicEventStickyCtaHint(event, 'Free')).toBe('This show has no new date yet.');
	});

	it('says that a show is over, not sold out', () => {
		const event = { status: 'over', pricingMode: 'fixed', isFull: true, remainingTickets: 0 } as const;
		expect(publicEventPrimaryActionLabel(event)).toBe('Show is over');
		expect(publicEventStickyCtaHint(event, '$18.00')).toBe('Tickets are no longer on sale.');
	});

	it('describes sticky CTA hints', () => {
		expect(publicEventStickyCtaHint({ status: 'published', pricingMode: 'free', isFull: false, remainingTickets: 0 }, 'Free')).toBe('0 spots left');
		expect(publicEventStickyCtaHint({ status: 'published', pricingMode: 'free', isFull: false, remainingTickets: 1 }, 'Free')).toBe('1 spot left');
		expect(publicEventStickyCtaHint({ status: 'published', pricingMode: 'fixed', isFull: false, remainingTickets: 0 }, '$18.00')).toBe('$18.00 · secure checkout');
		expect(publicEventStickyCtaHint({ status: 'published', pricingMode: 'fixed', isFull: false, remainingTickets: 5 }, '$18.00')).toBe('$18.00 · secure checkout');
		expect(publicEventStickyCtaHint({ status: 'published', pricingMode: 'free', isFull: true, remainingTickets: 0 }, 'Free')).toBe('No tickets remain for this event.');
	});
});
