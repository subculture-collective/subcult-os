import { postJSON } from '../api';
import type { ReminderEventDTO } from '../domain';
import { formatDateTime } from '../modules/eventEditor/eventEditorModel';
import { usePanel, type PageNotices } from '../modules/panels/usePanel';
import { plainWords } from '../modules/plainWords';
import { loadWorkspaceReminders } from '../modules/workspace/workspaceLoaders';

type WorkspaceRemindersPanelProps = {
  workspaceId: string;
  canManage: boolean;
  notices: PageNotices;
};

/** The log of reminder sweeps. Render it with a key that names the workspace. */
export function WorkspaceRemindersPanel({ workspaceId, canManage, notices }: WorkspaceRemindersPanelProps) {
  const { data: reminders, loading, busy, change, reload } = usePanel<ReminderEventDTO[]>({
    load: () => loadWorkspaceReminders(workspaceId),
    loadError: 'Unable to load reminder activity',
    notices,
  });

  if (!reminders && !loading) return null;

  function sweep() {
    void change('sweep', {
      request: () => postJSON<void>(`/api/workspaces/${workspaceId}/reminders/sweep`, {}),
      done: () => void reload(),
      error: 'Unable to sweep reminders',
    });
  }

  return (
    <section className="space-y-4 rounded-panel border border-stroke-subtle bg-surface-panel p-6">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Reminder activity</p>
          <h3 className="mt-2 text-2xl font-semibold text-fg-primary">
            {!reminders ? 'Loading reminders…' : `${reminders.length} reminder${reminders.length === 1 ? '' : 's'}`}
          </h3>
          <p className="mt-2 text-sm leading-6 text-fg-secondary">
            Reminder sweeps are logged here. The log leaves out commitment descriptions, staffing notes and public event text.
          </p>
        </div>

        {canManage ? (
          <button
            className="btn-primary px-4"
            type="button"
            onClick={sweep}
            disabled={busy !== null || !reminders}
          >
            {busy !== null ? 'Sweeping…' : 'Run reminder sweep'}
          </button>
        ) : null}
      </div>

      {!reminders ? (
        <p className="text-sm leading-6 text-fg-secondary">Loading reminder activity…</p>
      ) : reminders.length > 0 ? (
        <div className="space-y-3">
          {reminders.map((reminder) => (
            <article key={reminder.id} className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <p className="text-sm font-semibold text-fg-primary">{reminder.subject}</p>
                  <p className="mt-1 text-sm text-fg-secondary">
                    {reminder.recipientEmail} · {plainWords(reminder.reminderType)}
                  </p>
                </div>
                <span className="border border-stroke-subtle bg-surface-inset px-3 py-1 text-[0.7rem] font-semibold uppercase tracking-[0.2em] text-fg-primary">
                  {plainWords(reminder.status)}
                </span>
              </div>

              <div className="mt-3 flex flex-wrap gap-2 text-[0.7rem] uppercase tracking-[0.2em] text-fg-muted">
                <span className="border border-stroke-subtle bg-surface-inset px-3 py-1">Due {formatDateTime(reminder.dueAt)}</span>
                <span className="border border-stroke-subtle bg-surface-inset px-3 py-1">Preview {reminder.preview}</span>
                <span className="border border-stroke-subtle bg-surface-inset px-3 py-1">Created {formatDateTime(reminder.createdAt)}</span>
              </div>
            </article>
          ))}
        </div>
      ) : (
        <p className="rounded-2xl border border-dashed border-stroke-subtle bg-surface-inset p-4 text-sm leading-6 text-fg-secondary">No reminder activity yet.</p>
      )}
    </section>
  );
}
