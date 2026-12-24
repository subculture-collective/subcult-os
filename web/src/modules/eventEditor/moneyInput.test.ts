import { describe, expect, it } from 'vitest';
import { adjustmentAmountError, buildPayload, emptyForm, settlementAdjustmentPayload, ticketPriceError } from './eventEditorModel';

const adjustment = (amountDollars: string) => settlementAdjustmentPayload({ amountDollars, label: ' Bar ', reason: ' Recount ' });
const priced = (ticketPriceDollars: string) => buildPayload({ ...emptyForm(), startsAt: '2026-06-13T23:00', pricingMode: 'fixed', ticketPriceDollars });

describe('money typed into the event editor', () => {
	it('sends the cents of a readable adjustment', () => {
		expect(adjustment('-2.00')).toEqual({ amountCents: -200, label: 'Bar', reason: 'Recount' });
		expect(adjustment(' 19.99 ').amountCents).toBe(1999);
		expect(adjustment('-.5').amountCents).toBe(-50);
	});

	it.each(['', 'abc', '12abc', '1,50', '--2', '-', '1.234', '1e3', '0', '-0.00'])('refuses the adjustment %j', (value) => {
		expect(adjustmentAmountError(value)).not.toBeNull();
		expect(() => adjustment(value)).toThrow(adjustmentAmountError(value) as string);
	});

	it('sends the cents of a readable ticket price', () => {
		expect(priced('12.34').ticketPriceCents).toBe(1234);
		expect(priced('0.5').ticketPriceCents).toBe(50);
	});

	it.each(['', 'abc', '-5', '0.49', '10000.01'])('refuses the ticket price %j', (value) => {
		expect(ticketPriceError(value)).not.toBeNull();
		expect(() => priced(value)).toThrow(ticketPriceError(value) as string);
	});

	it('ignores the price of a free event', () => {
		expect(buildPayload({ ...emptyForm(), startsAt: '2026-06-13T23:00', pricingMode: 'free', ticketPriceDollars: 'abc' }).ticketPriceCents).toBe(0);
	});
});
