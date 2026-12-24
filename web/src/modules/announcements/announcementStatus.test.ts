import { describe, expect, it } from 'vitest';
import { announcementOutcome, announcementStatusLabel, isOverdue } from './announcementStatus';

const due = '2026-12-20T20:00:00Z';
const after = (minutes: number) => Date.parse(due) + minutes * 60_000;

describe('announcement status', () => {
  it('names a scheduled announcement that did not go out', () => {
    expect(announcementStatusLabel({ status: 'scheduled', scheduledFor: due }, after(3))).toBe('Overdue, not sent');
  });

  it('gives the worker time and leaves other states alone', () => {
    expect(announcementStatusLabel({ status: 'scheduled', scheduledFor: due }, after(1))).toBe('scheduled');
    expect(isOverdue({ status: 'dispatched', scheduledFor: due }, after(60))).toBe(false);
    expect(isOverdue({ status: 'draft' }, after(60))).toBe(false);
  });

  it.each([
    [{}, {}, 0, 'Nobody had confirmed, so it went to nobody.'],
    [{}, {}, 3, '3 waiting'],
    [{ accepted: 8, pending: 1, leased: 1 }, {}, 10, '8 sent, 2 waiting'],
    [{ withheld_consent: 1, failed: 1, quarantined: 2 }, {}, 4, '1 not sent, because the person stopped them or the address refuses email, 3 failed'],
    [{}, { accepted: 2, sending: 1, uncertain: 1 }, 4, '2 sent, 1 waiting, 1 failed'],
  ])('says what became of the emails: %j %j', (deliveryStatusCounts, listmonkStatusCounts, recipientCount, words) => {
    expect(announcementOutcome({ deliveryStatusCounts, listmonkStatusCounts, recipientCount } as Parameters<typeof announcementOutcome>[0])).toBe(words);
  });
});
