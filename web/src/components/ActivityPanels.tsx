import { api } from '../api';
import type { NotificationEventDTO, ReminderEventDTO } from '../domain';
import { loadEventEditorNotifications, loadEventEditorReminders } from '../modules/eventEditor/eventEditorLoaders';
import { formatDateTime } from '../modules/eventEditor/eventEditorModel';
import { usePanel, type PageNotices } from '../modules/panels/usePanel';
import { plainWords } from '../modules/plainWords';

type Entry = { id: string; subject: string; recipientEmail: string; status: string };

type ActivityPanelProps<T extends Entry> = {
  noun: 'notification' | 'reminder';
  title: string;
  about: string;
  load: () => Promise<T[] | null>;
  details: (entry: T) => string[];
  notices: PageNotices;
};

function ActivityPanel<T extends Entry>({ noun, title, about, load, details, notices }: ActivityPanelProps<T>) {
  const { data: entries, loading } = usePanel<T[]>({ load, loadError: `Unable to load ${noun} activity`, notices });

  if (!loading && !entries) return null;

  return (
    <section className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
      <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">{title} activity</p>
      <h2 className="mt-2 text-2xl font-bold text-fg-primary">
        {entries === null ? `Loading ${noun}s…` : `${entries.length} queued ${noun}${entries.length === 1 ? '' : 's'}`}
      </h2>
      <p className="mt-2 text-sm leading-6 text-fg-secondary">{about}</p>

      {entries === null ? (
        <p className="mt-4 text-sm leading-6 text-fg-secondary">Loading {noun} activity…</p>
      ) : entries.length > 0 ? (
        <div className="mt-4 space-y-3">
          {entries.map((entry) => (
            <article key={entry.id} className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <p className="text-sm font-semibold text-fg-primary">{entry.subject}</p>
                  <p className="mt-1 text-sm text-fg-secondary">{entry.recipientEmail}</p>
                </div>
                <span className="border border-stroke-subtle bg-surface-inset px-3 py-1 text-[0.7rem] font-semibold uppercase tracking-[0.2em] text-fg-primary">
                  {plainWords(entry.status)}
                </span>
              </div>

              <div className="mt-3 flex flex-wrap gap-2 text-[0.7rem] uppercase tracking-[0.2em] text-fg-muted">
                {details(entry).map((detail) => <span key={detail} className="border border-stroke-subtle bg-surface-inset px-3 py-1">{detail}</span>)}
              </div>
            </article>
          ))}
        </div>
      ) : (
        <p className="mt-4 rounded-2xl border border-dashed border-stroke-subtle bg-surface-inset p-4 text-sm leading-6 text-fg-secondary">No {noun} activity yet.</p>
      )}
    </section>
  );
}

type EventActivityProps = { eventId: string; notices: PageNotices };

/** Render it with a key that names the event. */
export function NotificationActivityPanel({ eventId, notices }: EventActivityProps) {
  return (
    <ActivityPanel<NotificationEventDTO>
      noun="notification"
      title="Notification"
      about="Recent notifications, logged without application messages, staffing notes or full email bodies."
      load={() => loadEventEditorNotifications(api, eventId)}
      details={(entry) => [`Type ${plainWords(entry.notificationType)}`, `Preview ${entry.preview}`, `Created ${formatDateTime(entry.createdAt)}`]}
      notices={notices}
    />
  );
}

/** Render it with a key that names the event. */
export function ReminderActivityPanel({ eventId, notices }: EventActivityProps) {
  return (
    <ActivityPanel<ReminderEventDTO>
      noun="reminder"
      title="Reminder"
      about="Reminder sweeps for this event, logged without commitment text, staffing notes or public copy."
      load={() => loadEventEditorReminders(api, eventId)}
      details={(entry) => [`Type ${plainWords(entry.reminderType)}`, `Preview ${entry.preview}`, `Due ${formatDateTime(entry.dueAt)}`]}
      notices={notices}
    />
  );
}
