import { useState, type FormEvent } from 'react';
import { api, postJSON } from '../api';
import type { EventArchiveDTO, EventDTO } from '../domain';
import { loadEventEditorArchive } from '../modules/eventEditor/eventEditorLoaders';
import { formatDateTime } from '../modules/eventEditor/eventEditorModel';
import { usePanel, type PageNotices } from '../modules/panels/usePanel';
import { plainWords } from '../modules/plainWords';
import { staffingKindLabel, staffingStatusLabel } from '../modules/runOfShow/runOfShowModel';

type EventArchivePanelProps = {
  event: Pick<EventDTO, 'id' | 'workspaceId'>;
  canManage: boolean;
  notices: PageNotices;
};

/** The private record of a closed event. Render it with a key that names the event. */
export function EventArchivePanel({ event, canManage, notices }: EventArchivePanelProps) {
  const { data: archive, setData, loading, busy, change } = usePanel<EventArchiveDTO>({
    load: () => loadEventEditorArchive(api, event.id),
    loadError: 'Unable to load archive',
    notices,
  });
  const [body, setBody] = useState('');

  if (!loading && !archive) return null;

  function addNote(submitEvent: FormEvent<HTMLFormElement>) {
    submitEvent.preventDefault();
    const note = body.trim();
    if (!note) {
      notices.setError('note body is required');
      return;
    }
    void change('note', {
      request: () => postJSON<EventArchiveDTO>(`/api/events/${event.id}/archive/notes`, { body: note }),
      done: (updated) => {
        setData(() => updated);
        setBody('');
      },
      success: () => 'Added the lesson.',
      error: 'Unable to add lesson',
    });
  }

  function seedNextDraft() {
    void change('seed', {
      request: () => postJSON<EventDTO>(`/api/events/${event.id}/archive/seed-draft`, {}),
      done: (seeded) => {
        setData((current) => (current ? { ...current, seededEventId: seeded.id } : current));
        notices.setMessage(`Seeded next draft: ${seeded.title}`);
      },
      error: 'Unable to seed next draft',
    });
  }

  return (
    <section className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
      <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Private archive</p>
      <h2 className="mt-2 text-2xl font-bold text-fg-primary">Lessons learned</h2>

      {!archive ? (
        <p className="mt-4 text-sm leading-6 text-fg-secondary">Loading private archive…</p>
      ) : (
        <>
          <p className="mt-2 text-sm text-fg-secondary">Status: private to the workspace</p>
          <p className="mt-2 rounded-2xl border border-stroke-subtle bg-surface-inset p-4 text-sm leading-6 text-fg-secondary">
            Private notes stay in the archive. The next draft starts clean.
          </p>
          <p className="mt-3 rounded-2xl border border-status-info/20 bg-status-surface-info p-4 text-sm leading-6 text-status-info">
            {archive.noteCount === 0
              ? 'Capture one lesson before seeding the next draft.'
              : 'Use these notes while planning the next event.'}
          </p>
          <div className="mt-3 flex flex-wrap gap-2 text-[0.7rem] uppercase tracking-[0.2em] text-fg-muted">
            <span className="border border-stroke-subtle bg-surface-inset px-3 py-1">Created {formatDateTime(archive.createdAt)}</span>
            <span className="border border-stroke-subtle bg-surface-inset px-3 py-1">Updated {formatDateTime(archive.updatedAt)}</span>
            <span className="border border-stroke-subtle bg-surface-inset px-3 py-1">Report {archive.reportId}</span>
            <span className="border border-stroke-subtle bg-surface-inset px-3 py-1">Settlement {archive.settlementId}</span>
          </div>
          <p className="mt-3 text-sm font-medium text-fg-primary">{archive.noteCount === 1 ? '1 note' : `${archive.noteCount} notes`}</p>

          <div className="mt-4 space-y-3">
            {archive.notes.length > 0 ? (
              archive.notes.map((note) => (
                <article key={note.id} className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
                  <p className="text-sm leading-6 text-fg-primary">{note.body}</p>
                  <p className="mt-2 text-xs uppercase tracking-[0.2em] text-fg-muted">{formatDateTime(note.createdAt)}</p>
                </article>
              ))
            ) : (
              <p className="rounded-2xl border border-dashed border-stroke-subtle bg-surface-inset p-4 text-sm leading-6 text-fg-secondary">No lessons yet.</p>
            )}
          </div>

          <div className="mt-4 rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
            <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Participant record</p>
            <p className="mt-2 text-sm leading-6 text-fg-secondary">Accepted and confirmed participants are preserved here without private emails or messages.</p>
            {archive.participants.length > 0 ? (
              <div className="mt-3 space-y-3">
                {archive.participants.map((participant) => (
                  <article key={participant.sourceApplicationId} className="rounded-2xl border border-stroke-subtle bg-surface-panel p-4">
                    <div className="flex flex-wrap items-start justify-between gap-3">
                      <div>
                        <p className="text-sm font-semibold text-fg-primary">{participant.participantName}</p>
                        <p className="mt-1 text-sm text-fg-secondary">Role {participant.roleName}</p>
                      </div>
                      <span className="border border-stroke-subtle bg-surface-inset px-3 py-1 text-[0.7rem] font-semibold uppercase tracking-[0.2em] text-fg-primary">
                        {plainWords(participant.status)}
                      </span>
                    </div>
                  </article>
                ))}
              </div>
            ) : (
              <p className="mt-3 rounded-2xl border border-dashed border-stroke-subtle bg-surface-inset p-4 text-sm leading-6 text-fg-secondary">No participants recorded.</p>
            )}
          </div>

          <div className="mt-4 rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
            <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Staffing record</p>
            <p className="mt-2 text-sm leading-6 text-fg-secondary">Non-cancelled staffing items are preserved here without private notes.</p>
            {archive.staffingItems.length > 0 ? (
              <div className="mt-3 space-y-3">
                {archive.staffingItems.map((item) => (
                  <article key={item.sourceStaffingItemId} className="rounded-2xl border border-stroke-subtle bg-surface-panel p-4">
                    <div className="flex flex-wrap items-start justify-between gap-3">
                      <div>
                        <p className="text-sm font-semibold text-fg-primary">{item.title}</p>
                        <p className="mt-1 text-sm text-fg-secondary">{staffingKindLabel(item.kind)}</p>
                      </div>
                      <span className="border border-stroke-subtle bg-surface-inset px-3 py-1 text-[0.7rem] font-semibold uppercase tracking-[0.2em] text-fg-primary">
                        {staffingStatusLabel(item.status)}
                      </span>
                    </div>
                    <div className="mt-3 flex flex-wrap gap-2 text-[0.7rem] uppercase tracking-[0.2em] text-fg-muted">
                      <span className="border border-stroke-subtle bg-surface-inset px-3 py-1">{item.assigneeName ?? 'Unassigned'}</span>
                    </div>
                  </article>
                ))}
              </div>
            ) : (
              <p className="mt-3 rounded-2xl border border-dashed border-stroke-subtle bg-surface-inset p-4 text-sm leading-6 text-fg-secondary">No staffing recorded.</p>
            )}
            {archive.staffingItems.some((item) => item.status !== 'completed') ? (
              <p className="mt-3 rounded-2xl border border-status-info/20 bg-status-surface-info p-4 text-sm leading-6 text-status-info">
                Unresolved staffing. Check it before planning the next draft.
              </p>
            ) : (
              <p className="mt-3 rounded-2xl border border-stroke-subtle bg-surface-inset p-4 text-sm leading-6 text-fg-secondary">
                Staffing record is ready for the next draft.
              </p>
            )}
          </div>

          {canManage ? (
            <>
              <div className="mt-4 rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
                <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Workspace archive</p>
                <p className="mt-2 text-sm leading-6 text-fg-secondary">Read the notes from this event, then go back to the archive or on to the next draft.</p>
                <div className="mt-3 flex flex-wrap gap-3 text-sm">
                  <a className="btn-secondary px-4" href={`/workspace?workspaceId=${event.workspaceId}`}>
                    Back to workspace archive
                  </a>
                  <a className="btn-primary px-4" href={`/events/${event.id}/public-archive`}>
                    Manage future public archive
                  </a>
                  {archive.seededEventId ? (
                    <a className="btn-primary px-4" href={`/events/${archive.seededEventId}?workspaceId=${event.workspaceId}`}>
                      Open seeded draft
                    </a>
                  ) : (
                    <button className="btn-primary px-4" type="button" onClick={seedNextDraft} disabled={busy !== null}>
                      {busy === 'seed' ? 'Seeding…' : 'Seed next draft'}
                    </button>
                  )}
                </div>
              </div>

              <form className="mt-4 space-y-4 rounded-2xl border border-stroke-subtle bg-surface-inset p-4" onSubmit={addNote}>
                <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Add lesson</p>
                <label className="block space-y-2 text-sm">
                  <span className="text-fg-secondary">Write a note for the next closeout</span>
                  <textarea
                    className="field min-h-28 py-3"
                    value={body}
                    onChange={(change) => setBody(change.target.value)}
                    placeholder="Move doors earlier."
                    disabled={busy !== null}
                  />
                </label>
                <button className="btn-primary px-4" type="submit" disabled={busy !== null}>
                  {busy === 'note' ? 'Saving…' : 'Add lesson'}
                </button>
              </form>
            </>
          ) : null}
        </>
      )}
    </section>
  );
}
