import type { AnnouncementDTO } from '../../domain';

// The worker checks every 30 seconds, so a healthy announcement leaves
// "scheduled" well inside this time.
const overdueAfterMs = 2 * 60_000;

type Scheduled = Pick<AnnouncementDTO, 'status' | 'scheduledFor'>;

export function isOverdue(announcement: Scheduled, now = Date.now()) {
  if (announcement.status !== 'scheduled' || !announcement.scheduledFor) return false;
  return now - Date.parse(announcement.scheduledFor) > overdueAfterMs;
}

export function announcementStatusLabel(announcement: Scheduled, now = Date.now()) {
  return isOverdue(announcement, now) ? 'Overdue, not sent' : announcement.status;
}
