import { describe, expect, it } from 'vitest';
import type { EventDTO } from '@/api/types';

import {
	buildEventEditPayload,
	createEmptyEventEditForm,
	createEventEditFormFromEvent,
	eventEditImageSelectionFromResult,
	eventEditReadinessWarnings,
	requireEventEditPayload,
	startMovesBy,
} from './eventEditModel';

function event(startsAt: string): EventDTO {
	return { id: 'event-a', workspaceId: 'workspace-a', title: 'Synthetic event', startsAt, endsAt: null, timeZone: null,
		publicDescription: 'Description', locationDisplay: 'Room', imageUrl: null, canUploadImage: true,
		ticketAllocation: 2, pricingMode: 'free', ticketPriceCents: 0, ticketCurrency: 'usd', refundNote: '', refundPolicy: '',
		reservedCount: 1, checkedInCount: 0, staffingOpenCount: 0, staffingAssignedCount: 0,
		staffingCompletedCount: 0, staffingCancelledCount: 0, status: 'published', publicSlug: 'event-a', cancelledAt: null, publicUrl: '/e/event-a', hiddenReason: null };
}

describe('eventEditModel', () => {
	it.each(['2026-06-18T10:15:45.123456Z', '2026-11-01T07:30:45.123456Z', '2026-11-01T01:30:45.123456-05:00'])('preserves the exact hydrated start %s during an unrelated edit', startsAt => {
		const form = createEventEditFormFromEvent(event(startsAt));
		expect(buildEventEditPayload({ ...form, publicDescription: 'Updated description' })?.startsAt).toBe(startsAt);
	});

	it('edits the start in the zone of the show, which the phone does not change', () => {
		const form = createEventEditFormFromEvent({ ...event('2026-06-14T00:00:00Z'), timeZone: 'America/New_York' });
		expect(form.startsAt).toBe('2026-06-13 20:00');
		expect(buildEventEditPayload({ ...form, startsAt: '2026-12-13 20:00' })).toMatchObject({ startsAt: '2026-12-14T01:00:00.000Z', timeZone: 'America/New_York' });
		expect(buildEventEditPayload(createEventEditFormFromEvent(event('2026-06-14T00:00:00Z')))).not.toHaveProperty('timeZone');
		expect(buildEventEditPayload(createEmptyEventEditForm())?.timeZone).toBe(Intl.DateTimeFormat().resolvedOptions().timeZone);
	});

	it('moves the end of a draft and its shifts with the start', () => {
		const saved: EventDTO = { ...event('2026-06-14T01:00:00Z'), endsAt: '2026-06-14T05:30:00Z', timeZone: 'America/Chicago', status: 'draft' };
		const form = createEventEditFormFromEvent(saved);
		expect(startMovesBy(form)).toBe(0);
		expect(buildEventEditPayload({ ...form, title: 'Renamed' })).not.toHaveProperty('moveShifts');
		expect(buildEventEditPayload({ ...form, title: 'Renamed' })).not.toHaveProperty('endsAt');
		const later = { ...form, startsAt: '2026-06-20 21:00' };
		expect(startMovesBy(later)).toBe((7 * 24 + 1) * 3_600_000);
		expect(buildEventEditPayload(later)).toMatchObject({ startsAt: '2026-06-21T02:00:00.000Z', endsAt: '2026-06-21T06:30:00.000Z', moveShifts: true });
		expect(buildEventEditPayload({ ...later, moveShifts: false })?.moveShifts).toBe(false);
		expect(startMovesBy({ ...form, startsAt: 'soon' })).toBe(0);
		expect(startMovesBy(createEmptyEventEditForm())).toBe(0);
		// Only an owner changes the end of a published show, by moving it on the website.
		expect(buildEventEditPayload({ ...createEventEditFormFromEvent({ ...saved, status: 'published' }), startsAt: '2026-06-13 21:00' })).not.toHaveProperty('endsAt');
	});

	it('parses a deliberately changed start instead of retaining the hydrated source', () => {
		const form = createEventEditFormFromEvent(event('2026-11-01T07:30:45.123456Z'));
		const changed = '2026-11-02 12:34';
		expect(buildEventEditPayload({ ...form, startsAt: changed })?.startsAt).toBe(new Date(changed.replace(' ', 'T')).toISOString());
		expect(buildEventEditPayload({ ...form, startsAt: changed })?.startsAt).not.toBe(form.startsAtSource);
	});
	it('does not retain an invalid source when the current input is valid', () => {
		const form = { ...createEmptyEventEditForm(), startsAt: '2026-11-02 12:34', startsAtSource: 'invalid' };
		expect(buildEventEditPayload(form)?.startsAt).toBe(new Date('2026-11-02T12:34').toISOString());
	});

	it.each([['12.50', 1250], ['12,50', 1250], ['12', 1200], ['12,5', 1250], ['.75', 75], ['19.99', 1999], [' 12.50 ', 1250]])('reads the price %s as %i cents', (ticketPriceDollars, cents) => {
		expect(buildEventEditPayload({ ...createEmptyEventEditForm(), pricingMode: 'fixed', ticketPriceDollars })?.ticketPriceCents).toBe(cents);
	});

	it.each(['1,200', '1,200.50', '12.505', '12 USD', '-5', '.', 'free'])('refuses the price %s instead of guessing', ticketPriceDollars => {
		const form = { ...createEmptyEventEditForm(), title: 'Show', publicDescription: 'Doors', locationDisplay: 'Room', pricingMode: 'fixed' as const, ticketPriceDollars };
		expect(() => requireEventEditPayload(form)).toThrow('Check the date, capacity, and price fields.');
	});

	it('builds a normalized payload', () => {
		const expectedStartsAt = new Date('2026-06-19 20:00').toISOString();
		const payload = buildEventEditPayload({
			...createEmptyEventEditForm(),
			title: ' Night Market ',
			startsAt: '2026-06-19 20:00',
			publicDescription: ' Doors at eight ',
			locationDisplay: ' Warehouse ',
			ticketAllocation: '25',
			pricingMode: 'fixed',
			ticketPriceDollars: '12.50',
			ticketCurrency: 'usd',
		});

		expect(payload).toMatchObject({
			title: 'Night Market',
			publicDescription: 'Doors at eight',
			locationDisplay: 'Warehouse',
			imageUrl: '',
			ticketAllocation: 25,
			pricingMode: 'fixed',
			ticketPriceCents: 1250,
			ticketCurrency: 'USD',
		});
		expect(payload?.startsAt).toBe(expectedStartsAt);
	});

	it('never sends the address of a picture, because pictures are uploaded', () => {
		const filled = { ...createEmptyEventEditForm(), startsAt: '2026-06-19 20:00', ticketAllocation: '5' };
		expect(buildEventEditPayload({ ...filled, imageUrl: 'file:///phone/picture.jpg' })).not.toHaveProperty('imageUrl');
		expect(buildEventEditPayload({ ...filled, imageUrl: '' })).toMatchObject({ imageUrl: '' });
	});

	it('reports readiness warnings for missing fields', () => {
		const warnings = eventEditReadinessWarnings({
			...createEmptyEventEditForm(),
			startsAt: 'not-a-date',
			ticketAllocation: '0',
			imageUrl: '',
			title: '',
			publicDescription: '',
			locationDisplay: '',
		}, null);
		expect(warnings).toEqual(
			expect.arrayContaining([
				'Add an event title.',
				'Use a valid start date/time.',
				'Add a public location.',
				'Add an attendee-facing description.',
				'Set ticket capacity greater than zero.',
				'Add a hero image for the public page.',
			]),
		);
	});

	it('maps an image picker result to selection state', () => {
		const selected = eventEditImageSelectionFromResult({
			canceled: false,
			assets: [{ uri: 'https://cdn.example.test/image.png' }],
		} as never);

		expect(selected).toEqual({
			selectedImage: { uri: 'https://cdn.example.test/image.png' },
			imageUrl: 'https://cdn.example.test/image.png',
			notice: 'Image selected. Save the event to upload it.',
		});
	});

	it('requires complete publishable payload', () => {
		expect(() => requireEventEditPayload({
			...createEmptyEventEditForm(),
			title: 'Ready',
			publicDescription: 'Desc',
			locationDisplay: 'Venue',
			startsAt: 'not-a-date',
			ticketAllocation: '0',
		})).toThrow('Check the date, capacity, and price fields.');
	});
});
