import { describe, expect, it } from 'vitest';
import { formatShowClock, formatShowDay, formatShowHour, formatShowTime, fromInputValue, phoneTimeZone, toInputValue } from './showTime';

describe('show times', () => {
	it('says when a show is where it happens, and names the zone', () => {
		expect(formatShowTime('2026-06-14T00:00:00Z', 'America/New_York')).toBe('Jun 13, 2026, 8:00 PM EDT');
		expect(formatShowDay('2026-06-14T00:00:00Z', 'America/New_York')).toBe('Jun 13');
		expect(formatShowHour('2026-12-14T01:00:00Z', 'America/New_York')).toBe('8:00 PM EST');
		expect(formatShowClock('2026-12-14T01:00:00Z', 'America/New_York')).toBe('8:00 PM');
	});

	it('uses the zone of the phone for an event without one, or with one the phone does not know', () => {
		const here = formatShowTime('2026-06-14T00:00:00Z', phoneTimeZone());
		expect(formatShowTime('2026-06-14T00:00:00Z', null)).toBe(here);
		expect(formatShowTime('2026-06-14T00:00:00Z', 'Mars/Olympus_Mons')).toBe(here);
		expect([formatShowTime('soon', null), formatShowHour('soon', null)]).toEqual(['soon', '']);
	});

	it.each([
		['2026-03-08 01:59', 'America/New_York', '2026-03-08T06:59:00.000Z'],
		['2026-03-08 03:00', 'America/New_York', '2026-03-08T07:00:00.000Z'],
		['2026-11-01 01:30', 'America/New_York', '2026-11-01T05:30:00.000Z'], // The first of two.
		['2026-11-01 02:00', 'America/New_York', '2026-11-01T07:00:00.000Z'],
		['2026-01-01 00:00', 'Pacific/Auckland', '2025-12-31T11:00:00.000Z'],
		['2026-01-01 12:15', 'Asia/Kolkata', '2026-01-01T06:45:00.000Z'],
	])('reads %s in %s as %s, and shows it the same', (typed, zone, instant) => {
		expect(fromInputValue(typed, zone)).toBe(instant);
		expect(toInputValue(instant, zone)).toBe(typed);
	});

	it('refuses a time that does not exist', () => {
		for (const typed of ['2026-03-08 02:30', 'soon', '']) expect(fromInputValue(typed, 'America/New_York')).toBeNull();
		expect(toInputValue('soon', 'America/New_York')).toBe('');
	});
});
