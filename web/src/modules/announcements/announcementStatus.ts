import type { AnnouncementDTO, AnnouncementStatus } from '../../domain';

// The worker checks every 30 seconds, so a healthy announcement leaves
// "scheduled" well inside this time.
const overdueAfterMs = 2 * 60_000;

type Scheduled = Pick<AnnouncementDTO, 'status' | 'scheduledFor'>;

export function isOverdue(announcement: Scheduled, now = Date.now()) {
  if (announcement.status !== 'scheduled' || !announcement.scheduledFor) return false;
  return now - Date.parse(announcement.scheduledFor) > overdueAfterMs;
}

const labels: Record<AnnouncementStatus, string> = {
  draft: 'draft', scheduled: 'scheduled', cancelled: 'cancelled', dispatching: 'going out', dispatched: 'sent',
};

export function announcementStatusLabel(announcement: Scheduled, now = Date.now()) {
  return isOverdue(announcement, now) ? 'Overdue, not sent' : labels[announcement.status];
}

// What became of the emails, for the statuses of this site's own mail and of listmonk's.
const outcomes: [string, string[]][] = [
  ['sent', ['accepted']],
  ['waiting', ['held', 'pending', 'leased', 'sending']],
  ['not sent, because the person stopped them or the address refuses email', ['suppressed', 'withheld', 'withheld_consent', 'withheld_authority']],
];

/** What became of the emails of an announcement, such as "8 sent, 2 waiting". */
export function announcementOutcome(announcement: Pick<AnnouncementDTO, 'recipientCount' | 'deliveryStatusCounts' | 'listmonkStatusCounts'>) {
  const counts = [...Object.entries(announcement.deliveryStatusCounts), ...Object.entries(announcement.listmonkStatusCounts)];
  if (!counts.length) return announcement.recipientCount ? `${announcement.recipientCount} waiting` : 'Nobody had confirmed, so it went to nobody.';
  const known = outcomes.flatMap(([, statuses]) => statuses);
  const total = (match: (status: string) => boolean) => counts.reduce((sum, [status, count]) => sum + (match(status) ? count : 0), 0);
  return [...outcomes.map(([words, statuses]) => [words, total((status) => statuses.includes(status))] as const),
    ['failed', total((status) => !known.includes(status))] as const,
  ].filter(([, count]) => count > 0).map(([words, count]) => `${count} ${words}`).join(', ');
}
