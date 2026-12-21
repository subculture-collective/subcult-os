import { describe, expect, it } from 'vitest';
import { announcementStatusLabel, isOverdue } from './announcementStatus';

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
});
