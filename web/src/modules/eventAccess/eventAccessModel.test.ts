import { describe, expect, it } from 'vitest';
import { toInputValue } from '../showTime/showTime';
import { accessExpiry, accessTimestamp, accessValues, nextAccessRetry, unknownAccessEntry } from './eventAccessModel';

describe('event access information', () => {
  it('keeps unknown distinct from negative assertions and text availability', () => {
    expect(unknownAccessEntry('entry').effectiveValue).toBe('unknown');
    expect(accessValues('entry')).toEqual(['unknown', 'yes', 'no']);
    expect(accessValues('seating')).toEqual(['unknown', 'available', 'limited', 'not_available']);
    expect(accessValues('sensory')).toEqual(['unknown', 'known']);
  });
  it('reads a review time where the person is and keeps one that was not changed', () => {
    const saved = '2026-10-01T12:30:47.123Z';
    expect(accessTimestamp(toInputValue(saved, undefined), saved)).toBe(saved);
    expect(accessTimestamp('2026-10-01T12:31', saved)).toBe(new Date(2026, 9, 1, 12, 31).toISOString());
    expect(accessTimestamp('')).toBeNull();
    expect(() => accessTimestamp('yesterday')).toThrow();
  });
  it('expires at the exact deadline without expiring an undated unknown or an assertion without expiry', () => {
    const entry = { ...unknownAccessEntry('entry'), value: 'yes' as const, expiresAt: '2026-10-01T12:30:00Z' };
    expect(accessExpiry(entry, Date.parse('2026-10-01T12:29:59Z'))).toBe(false);
    expect(accessExpiry(entry, Date.parse('2026-10-01T12:30:00Z'))).toBe(true);
    expect(accessExpiry(unknownAccessEntry('entry'), Date.now())).toBe(false);
  });
  it('keeps replay identity only while the event, topic and decision payload are unchanged', () => {
    const first = nextAccessRetry(null, 'event-a:entry:revision-1', () => 'first');
    expect(nextAccessRetry(first, 'event-a:entry:revision-1', () => 'unused')).toBe(first);
    expect(nextAccessRetry(first, 'event-b:entry:revision-1', () => 'changed').key).toBe('changed');
    expect(nextAccessRetry(first, 'event-a:bathrooms:revision-1', () => 'topic').key).toBe('topic');
  });
});
