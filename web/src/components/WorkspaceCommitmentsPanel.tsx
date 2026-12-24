import { useState, type FormEvent } from 'react';
import { patchJSON, postJSON } from '../api';
import type { CommitmentDTO, EventDTO } from '../domain';
import { buildCommitmentCounts } from '../modules/eventEditor/eventEditorModel';
import { PanelLoading } from './PanelLoading';
import { usePanel, type PageNotices } from '../modules/panels/usePanel';
import { formatShowTime, fromInputValue, typedTimesNote } from '../modules/showTime/showTime';
import { loadWorkspaceCommitments } from '../modules/workspace/workspaceLoaders';
import { commitmentStatusLabel, commitmentStatusTone, emptyCommitmentForm, sortCommitments } from '../modules/workspace/workspaceModel';

type WorkspaceCommitmentsPanelProps = {
  workspaceId: string;
  /** Names the event of a commitment, and lists the events a new one can belong to. */
  events: Pick<EventDTO, 'id' | 'title' | 'timeZone'>[];
  canManage: boolean;
  /** Crew get only the commitments that they own. */
  onlyOwn: boolean;
  notices: PageNotices;
};

/** The workspace's commitments. Render it with a key that names the workspace. */
export function WorkspaceCommitmentsPanel({ workspaceId, events, canManage, onlyOwn, notices }: WorkspaceCommitmentsPanelProps) {
  const { data: commitments, setData, loading, busy, change } = usePanel<CommitmentDTO[]>({
    load: () => loadWorkspaceCommitments(workspaceId).then(sortCommitments),
    loadError: 'Unable to load commitments',
    notices,
  });
  const [form, setForm] = useState(emptyCommitmentForm);
  const commitmentsUrl = `/api/workspaces/${workspaceId}/commitments`;

  if (!commitments) return loading ? <PanelLoading title="Commitments" /> : null;
  const counts = buildCommitmentCounts(commitments);
  const eventById = new Map(events.map((event) => [event.id, event] as const));
  const formZone = eventById.get(form.eventId)?.timeZone;

  function create(submitEvent: FormEvent<HTMLFormElement>) {
    submitEvent.preventDefault();
    const title = form.title.trim();
    if (!title) {
      notices.setError('Enter a commitment title before saving it.');
      return;
    }
    void change('new', {
      request: async () => postJSON<CommitmentDTO>(commitmentsUrl, {
        title,
        description: form.description.trim(),
        dueAt: form.dueAt ? fromInputValue(form.dueAt, formZone) : undefined,
        eventId: form.eventId || undefined,
      }),
      done: (created) => {
        setData((current) => sortCommitments([...(current ?? []), created]));
        setForm(emptyCommitmentForm());
      },
      success: (created) => `Added ${created.title}.`,
      error: 'Unable to save commitment',
    });
  }

  function setStatus(commitmentId: string, status: CommitmentDTO['status']) {
    void change(commitmentId, {
      request: () => patchJSON<CommitmentDTO>(`${commitmentsUrl}/${commitmentId}`, { status }),
      done: (updated) => setData((current) => sortCommitments([...(current ?? []).filter((commitment) => commitment.id !== updated.id), updated])),
      success: (updated) => `Updated ${updated.title}.`,
      error: 'Unable to update commitment',
    });
  }

  return (
    <section className="space-y-4 rounded-panel border border-stroke-subtle bg-surface-panel p-6">
      <div>
        <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Commitments</p>
        <p className="mt-2 text-sm leading-6 text-fg-secondary">Who promised what, and by when. Private to the workspace.</p>
      </div>

      <div className="grid grid-cols-[repeat(auto-fit,minmax(min(7.5rem,100%),1fr))] gap-3 text-sm">
        <div className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
          <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Open</p>
          <p className="mt-2 text-2xl font-semibold text-fg-primary">{counts.open}</p>
        </div>
        <div className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
          <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Done</p>
          <p className="mt-2 text-2xl font-semibold text-fg-primary">{counts.done}</p>
        </div>
        <div className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
          <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Cancelled</p>
          <p className="mt-2 text-2xl font-semibold text-fg-primary">{counts.cancelled}</p>
        </div>
      </div>

      {commitments.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-stroke-subtle bg-surface-inset p-5 text-sm text-fg-secondary">
          <p className="font-medium text-fg-primary">{onlyOwn ? 'You have no commitments here.' : 'No commitments yet.'}</p>
        </div>
      ) : (
        <div className="space-y-3">
          {commitments.map((commitment) => {
            const event = eventById.get(commitment.eventId ?? '');
            return <article key={commitment.id} className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <p className="text-lg font-bold text-fg-primary">{commitment.title}</p>
                  <p className="mt-1 text-sm text-fg-secondary">
                    {commitment.dueAt ? `Due ${formatShowTime(commitment.dueAt, event?.timeZone)}` : 'No due date'}
                    {commitment.eventId ? ` · ${event?.title ?? 'Workspace event'}` : ' · Workspace level'}
                  </p>
                </div>
                <span className={`border px-3 py-1 text-xs uppercase tracking-[0.2em] ${commitmentStatusTone(commitment.status)}`}>
                  {commitmentStatusLabel(commitment.status)}
                </span>
              </div>
              <p className="mt-3 text-sm leading-6 text-fg-secondary">{commitment.description || 'No private description yet.'}</p>

              {canManage ? (
                <div className="mt-4 flex flex-wrap gap-2 text-sm">
                  <button
                    className="btn-primary px-3"
                    type="button"
                    onClick={() => setStatus(commitment.id, 'done')}
                    disabled={busy !== null}
                  >
                    Mark done
                  </button>
                  <button
                    className="btn-secondary px-3"
                    type="button"
                    onClick={() => setStatus(commitment.id, 'open')}
                    disabled={busy !== null}
                  >
                    Reopen
                  </button>
                  <button
                    className="btn-danger px-3 text-sm"
                    type="button"
                    onClick={() => setStatus(commitment.id, 'cancelled')}
                    disabled={busy !== null}
                  >
                    Cancel
                  </button>
                </div>
              ) : null}
            </article>;
          })}
        </div>
      )}

      {canManage ? (
        <form className="space-y-4 rounded-2xl border border-stroke-subtle bg-surface-inset p-4" onSubmit={create}>
          <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Add commitment</p>
          <label className="block space-y-2 text-sm">
            <span className="text-fg-secondary">Title</span>
            <input
              className="field py-3"
              value={form.title}
              onChange={(event) => setForm((current) => ({ ...current, title: event.target.value }))}
              required
            />
          </label>
          <label className="block space-y-2 text-sm">
            <span className="text-fg-secondary">Description</span>
            <textarea
              className="field min-h-28 py-3"
              value={form.description}
              onChange={(event) => setForm((current) => ({ ...current, description: event.target.value }))}
            />
          </label>
          <label className="block space-y-2 text-sm">
            <span className="text-fg-secondary">Due at</span>
            <input
              className="field py-3"
              type="datetime-local"
              value={form.dueAt}
              onChange={(event) => setForm((current) => ({ ...current, dueAt: event.target.value }))}
            />
          </label>
          <label className="block space-y-2 text-sm">
            <span className="text-fg-secondary">Event</span>
            <select
              className="field py-3"
              value={form.eventId}
              onChange={(event) => setForm((current) => ({ ...current, eventId: event.target.value }))}
            >
              <option value="">Workspace only</option>
              {events.map((event) => (
                <option key={event.id} value={event.id}>
                  {event.title}
                </option>
              ))}
            </select>
          </label>
          <p className="text-sm leading-6 text-fg-secondary">{typedTimesNote(formZone)}</p>
          <button className="btn-primary px-4" type="submit" disabled={busy !== null}>
            Add commitment
          </button>
        </form>
      ) : null}
    </section>
  );
}
