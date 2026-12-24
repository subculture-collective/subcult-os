import { describe, expect, it } from 'vitest';
import { formatShowEnd, formatShowTime, formatShowTimeInFull, fromInputValue, showPhase, toInputValue, viewerTimeZone } from './showTime';

const skipped = 'This local time does not exist because the clock changes. Choose another time.';

describe('show times', () => {
  it('says when a show is where it happens, and names the zone', () => {
    expect(formatShowTime('2026-06-14T00:00:00Z', 'America/New_York')).toBe('Jun 13, 2026, 8:00 PM EDT');
    expect(formatShowTime('2026-12-14T01:00:00Z', 'America/New_York')).toBe('Dec 13, 2026, 8:00 PM EST');
    expect(formatShowTimeInFull('2026-06-14T00:00:00Z', 'Asia/Tokyo')).toBe('Sunday, June 14, 2026 at 9:00 AM GMT+9');
  });

  it('says when a show ends, with the date only when the night is not enough', () => {
    const show = { startsAt: '2026-06-19T01:00:00Z', endsAt: '2026-06-19T07:30:00Z', timeZone: 'America/Chicago' };
    expect(formatShowEnd(show)).toBe('2:30 AM CDT');
    expect(formatShowEnd({ ...show, endsAt: '2026-06-21T07:30:00Z' })).toBe('Jun 21, 2026, 2:30 AM CDT');
  });

  it('takes a show without an end to be over after half a day', () => {
    const at = (now: string, endsAt?: string) => showPhase({ startsAt: '2026-06-18T20:00:00Z', endsAt }, Date.parse(now));
    expect([at('2026-06-18T19:59:00Z'), at('2026-06-18T20:00:00Z'), at('2026-06-19T07:59:00Z'), at('2026-06-19T08:00:00Z')]).toEqual(['before', 'on', 'on', 'over']);
    expect(at('2026-06-20T08:00:00Z', '2026-06-21T02:00:00Z')).toBe('on');
  });

  it('uses the zone of the viewer for an event without one, or with one the browser does not know', () => {
    const here = formatShowTime('2026-06-14T00:00:00Z', viewerTimeZone());
    expect(formatShowTime('2026-06-14T00:00:00Z', null)).toBe(here);
    expect(formatShowTime('2026-06-14T00:00:00Z', 'Mars/Olympus_Mons')).toBe(here);
    expect(formatShowTime('soon', null)).toBe('soon');
  });

  it.each([
    ['2026-03-07T20:00', 'America/New_York', '2026-03-08T01:00:00.000Z'],
    ['2026-03-08T01:59', 'America/New_York', '2026-03-08T06:59:00.000Z'],
    ['2026-03-08T03:00', 'America/New_York', '2026-03-08T07:00:00.000Z'],
    ['2026-03-08T20:00', 'America/New_York', '2026-03-09T00:00:00.000Z'],
    ['2026-11-01T00:59', 'America/New_York', '2026-11-01T04:59:00.000Z'],
    ['2026-11-01T01:30', 'America/New_York', '2026-11-01T05:30:00.000Z'], // The first of two.
    ['2026-11-01T02:00', 'America/New_York', '2026-11-01T07:00:00.000Z'],
    ['2026-01-01T00:00', 'Pacific/Auckland', '2025-12-31T11:00:00.000Z'],
    ['2026-01-01T00:00', 'Asia/Kolkata', '2025-12-31T18:30:00.000Z'],
    ['2026-01-01T00:00', 'UTC', '2026-01-01T00:00:00.000Z'],
  ])('reads %s in %s as %s, and shows it the same', (typed, zone, instant) => {
    expect(fromInputValue(typed, zone)).toBe(instant);
    expect(toInputValue(instant, zone)).toBe(typed);
  });

  it('refuses a time that does not exist', () => {
    expect(() => fromInputValue('2026-03-08T02:30', 'America/New_York')).toThrow(skipped);
    expect(() => fromInputValue('2026-04-05T02:30', 'Australia/Lord_Howe')).not.toThrow();
    expect(() => fromInputValue('2026-10-04T02:15', 'Australia/Lord_Howe')).toThrow(skipped); // Clocks there change by half an hour.
    expect(() => fromInputValue('', 'UTC')).toThrow('Choose a valid local date and time.');
    expect(toInputValue('soon', 'UTC')).toBe('');
  });

  it('uses the zone of the viewer when there is none', () => {
    const typed = '2026-06-13T20:00';
    expect(fromInputValue(typed, null)).toBe(new Date(typed).toISOString());
    expect(toInputValue(fromInputValue(typed, undefined), null)).toBe(typed);
  });
});
