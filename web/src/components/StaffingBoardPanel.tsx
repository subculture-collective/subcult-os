import { useState, type FormEvent } from 'react';
import { api, patchJSON, postJSON } from '../api';
import type { EventRoleDTO, EventStaffingItemDTO } from '../domain';
import { loadEventEditorStaffing } from '../modules/eventEditor/eventEditorLoaders';
import { buildStaffingCounts, buildStaffingGroups } from '../modules/eventEditor/eventEditorModel';
import { fromInputValue, typedTimesNote } from '../modules/showTime/showTime';
import { usePanel, type PageNotices } from '../modules/panels/usePanel';
import {
  buildCreateRunOfShowPayload,
  cancelStaffingQuestion,
  emptyRunOfShowForm,
  sortRunOfShowItems,
  staffingKindLabel,
  staffingStatusLabel,
  staffingWindowLabel,
} from '../modules/runOfShow/runOfShowModel';
import { ConfirmAction } from '../ui/ConfirmAction';
import { StaffingShiftClaimsPanel } from './StaffingShiftClaimsPanel';

type Option = { value: string; label: string };

type StaffingBoardPanelProps = {
  eventId: string;
  timeZone: string | null;
  canManage: boolean;
  roles: EventRoleDTO[];
  assignees: { members: Option[]; participants: Option[] };
  notices: PageNotices;
  /** An update can queue a notification, which the page lists elsewhere. */
  onChanged: () => void;
};

/** An event's tasks and shifts. Render it with a key that names the event. */
export function StaffingBoardPanel({ eventId, timeZone, canManage, roles, assignees, notices, onChanged }: StaffingBoardPanelProps) {
  const { data: board, setData: setBoard, loading, busy, change } = usePanel<EventStaffingItemDTO[]>({
    load: () => loadEventEditorStaffing(api, eventId),
    loadError: 'Unable to load staffing board',
    notices,
  });
  const [form, setForm] = useState(emptyRunOfShowForm);

  if (!loading && !board) return null;
  const counts = buildStaffingCounts(board);

  function replaceItem(updated: EventStaffingItemDTO) {
    setBoard((current) => sortRunOfShowItems((current ?? []).map((item) => (item.id === updated.id ? updated : item))));
  }

  function createItem(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!form.title.trim()) {
      notices.setError('title is required');
      return;
    }
    void change('new', {
      request: async () => postJSON<EventStaffingItemDTO>(`/api/events/${eventId}/staffing`, buildCreateRunOfShowPayload(
        form,
        form.startsAt ? fromInputValue(form.startsAt, timeZone) : null,
        form.endsAt ? fromInputValue(form.endsAt, timeZone) : null,
      )),
      done: (created) => {
        setBoard((current) => sortRunOfShowItems([...(current ?? []), created]));
        setForm(emptyRunOfShowForm());
      },
      success: (created) => `Added ${created.title}.`,
      error: 'Unable to create staffing item',
    });
  }

  function updateItem(itemId: string, payload: Record<string, unknown>) {
    void change(itemId, {
      request: () => patchJSON<EventStaffingItemDTO>(`/api/events/${eventId}/staffing/${itemId}`, payload),
      done: (updated) => {
        replaceItem(updated);
        onChanged();
      },
      success: (updated) => `Updated ${updated.title}.`,
      error: 'Unable to update staffing item',
    });
  }

  function assignItem(itemId: string, event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const [kind, id] = String(new FormData(event.currentTarget).get('assignee') ?? '').split(':', 2);
    if (id && kind === 'member') updateItem(itemId, { assignedPersonId: id });
    else if (id && kind === 'participant') updateItem(itemId, { assignedApplicationId: id });
    else notices.setError('Select an assignee');
  }

  return (
    <section className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
      <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Staffing</p>
      <h2 className="mt-2 text-2xl font-bold text-fg-primary">Staffing board</h2>
      <a className="mt-2 inline-block text-sm underline underline-offset-4" href={`/events/${eventId}/input-list`}>Open private input list / tech sheets</a>
      <p className="mt-2 text-sm leading-6 text-fg-secondary">Track tasks and shifts, then assign them to workspace members or accepted participants. People get an email when they get or lose a place on one that is still to come.</p>

      <div className="mt-4 grid grid-cols-[repeat(auto-fit,minmax(min(7.5rem,100%),1fr))] gap-3">
        {([
          ['open', 'Open'],
          ['assigned', 'Assigned'],
          ['completed', 'Completed'],
          ['cancelled', 'Cancelled'],
        ] as const).map(([status, label]) => (
          <div key={status} className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
            <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">{label}</p>
            <p className="mt-2 text-lg font-bold text-fg-primary">{counts[status]}</p>
          </div>
        ))}
      </div>

      {canManage ? (
        <form className="mt-4 space-y-4 rounded-2xl border border-stroke-subtle bg-surface-inset p-4" onSubmit={createItem}>
          <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Add staffing item</p>
          <div className="grid gap-4 md:grid-cols-2">
            <label className="block space-y-2 text-sm">
              <span className="text-fg-secondary">Title</span>
              <input
                className="field py-3"
                value={form.title}
                onChange={(event) => setForm((current) => ({ ...current, title: event.target.value }))}
                required
                disabled={busy !== null}
              />
            </label>
            <label className="block space-y-2 text-sm">
              <span className="text-fg-secondary">Kind</span>
              <select
                className="field py-3"
                value={form.kind}
                onChange={(event) => setForm((current) => ({ ...current, kind: event.target.value as EventStaffingItemDTO['kind'] }))}
                disabled={busy !== null}
              >
                <option value="task">Task</option>
                <option value="shift">Shift</option>
              </select>
            </label>
          </div>

          <label className="block space-y-2 text-sm">
            <span className="text-fg-secondary">Operator notes</span>
            <textarea
              className="field min-h-28 py-3"
              value={form.notes}
              onChange={(event) => setForm((current) => ({ ...current, notes: event.target.value }))}
              disabled={busy !== null}
            />
          </label>

          <label className="block space-y-2 text-sm">
            <span className="text-fg-secondary">Participant requirements</span>
            <textarea
              className="field min-h-28 py-3"
              value={form.participantRequirements}
              onChange={(event) => setForm((current) => ({ ...current, participantRequirements: event.target.value }))}
              disabled={busy !== null}
            />
            <span className="block text-xs leading-5 text-fg-muted">Shared with the assigned person through their participant portal. Keep operator notes separate.</span>
          </label>

          <div className="grid grid-cols-[repeat(auto-fit,minmax(min(15rem,100%),1fr))] gap-4">
            <label className="block space-y-2 text-sm">
              <span className="text-fg-secondary">Starts at</span>
              <input
                className="field py-3"
                type="datetime-local"
                value={form.startsAt}
                onChange={(event) => setForm((current) => ({ ...current, startsAt: event.target.value }))}
                disabled={busy !== null}
              />
            </label>
            <label className="block space-y-2 text-sm">
              <span className="text-fg-secondary">Ends at</span>
              <input
                className="field py-3"
                type="datetime-local"
                value={form.endsAt}
                onChange={(event) => setForm((current) => ({ ...current, endsAt: event.target.value }))}
                disabled={busy !== null}
              />
            </label>
          </div>
          <p className="text-sm leading-6 text-fg-secondary">{typedTimesNote(timeZone)}</p>

          <button className="btn-primary px-4" type="submit" disabled={busy !== null}>
            {busy === 'new' ? 'Saving…' : 'Add staffing item'}
          </button>
        </form>
      ) : null}

      {loading && !board ? <p className="mt-4 text-sm leading-6 text-fg-secondary">Loading staffing board…</p> : null}

      {!loading && board ? (
        <div className="mt-4 space-y-4">
          {buildStaffingGroups(board).map(({ kind, label, items }) => (
            <div key={kind} className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
              <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">{label}</p>

              {items.length > 0 ? (
                <div className="mt-3 space-y-3">
                  {items.map((item) => (
                    <article key={item.id} className="rounded-2xl border border-stroke-subtle bg-surface-panel p-4">
                      <div className="flex flex-wrap items-start justify-between gap-3">
                        <div>
                          <p className="text-sm font-semibold text-fg-primary">{item.title}</p>
                          <p className="mt-1 text-sm leading-6 text-fg-secondary">{item.notes || 'No operator notes yet.'}</p>
                        </div>
                        <span className="border border-stroke-subtle bg-surface-inset px-3 py-1 text-[0.7rem] font-semibold uppercase tracking-[0.2em] text-fg-primary">
                          {staffingStatusLabel(item.status)}
                        </span>
                      </div>

                      <div className="mt-3 flex flex-wrap gap-2 text-[0.7rem] uppercase tracking-[0.2em] text-fg-muted">
                        <span className="border border-stroke-subtle bg-surface-inset px-3 py-1">{staffingKindLabel(item.kind)}</span>
                        <span className="border border-stroke-subtle bg-surface-inset px-3 py-1">{staffingWindowLabel(item, timeZone)}</span>
                        <span className="border border-stroke-subtle bg-surface-inset px-3 py-1">{item.assigneeName ?? 'Unassigned'}</span>
                        {item.kind === 'shift' ? <span className="border border-stroke-subtle bg-surface-inset px-3 py-1">{item.filledCount ?? 0}/{item.capacity ?? 1} places</span> : null}
                      </div>

                      {canManage ? (
                        <div className="mt-4 space-y-3">
                          {item.kind === 'shift' ? (
                            <StaffingShiftClaimsPanel
                              eventId={eventId}
                              item={item}
                              roles={roles}
                              memberOptions={assignees.members}
                              onUpdated={replaceItem}
                            />
                          ) : null}
                          <form
                            key={`${item.id}:${item.updatedAt}`}
                            className="space-y-2"
                            onSubmit={(submitEvent) => {
                                submitEvent.preventDefault();
                                const form = new FormData(submitEvent.currentTarget);
                                updateItem(item.id, { participantRequirements: String(form.get('participantRequirements') ?? '') });
                            }}
                          >
                            <label className="block space-y-2 text-sm">
                              <span className="text-fg-secondary">Participant requirements</span>
                              <textarea name="participantRequirements" defaultValue={item.participantRequirements} className="field min-h-24 py-3" disabled={busy !== null} />
                            </label>
                            <p className="text-xs leading-5 text-fg-muted">Shared with the assigned person through their participant portal. It is never copied from operator notes.</p>
                            <button className="btn-secondary px-4 text-sm" type="submit" disabled={busy !== null}>Save participant requirements</button>
                          </form>
                          <form
                            key={`${item.id}:${item.assignedPersonId ?? item.assignedApplicationId ?? 'none'}`}
                            className="flex flex-wrap items-end gap-3"
                            onSubmit={(submitEvent) => {
                              assignItem(item.id, submitEvent);
                            }}
                          >
                            <label className="block min-w-[min(16rem,100%)] space-y-2 text-sm">
                              <span className="text-fg-secondary">Assign to</span>
                              <select
                                className="field py-3"
                                name="assignee"
                                defaultValue={item.assignedPersonId ? `member:${item.assignedPersonId}` : item.assignedApplicationId ? `participant:${item.assignedApplicationId}` : ''}
                                disabled={busy !== null}
                              >
                                <option value="">Select an assignee</option>
                                <optgroup label="Workspace members">
                                  {assignees.members.map((option) => (
                                    <option key={option.value} value={option.value}>
                                      {option.label}
                                    </option>
                                  ))}
                                </optgroup>
                                <optgroup label="Accepted participants">
                                  {assignees.participants.map((option) => (
                                    <option key={option.value} value={option.value}>
                                      {option.label}
                                    </option>
                                  ))}
                                </optgroup>
                              </select>
                            </label>

                            <button className="btn-primary px-4" type="submit" disabled={busy !== null}>
                              {busy === item.id ? 'Saving…' : 'Assign'}
                            </button>
                          </form>

                          <div className="flex flex-wrap gap-3 text-sm">
                            <button
                              className="btn-secondary px-4"
                              type="button"
                              onClick={() => updateItem(item.id, { clearAssignee: true })}
                              disabled={busy !== null || (!item.assignedPersonId && !item.assignedApplicationId)}
                            >
                              Clear assignee
                            </button>
                            <button
                              className="btn-primary px-4"
                              type="button"
                              onClick={() => updateItem(item.id, { status: 'completed' })}
                              disabled={busy !== null || item.status === 'completed'}
                            >
                              Mark completed
                            </button>
                            {item.filledCount > 0 && item.status !== 'cancelled' ? (
                              <ConfirmAction
                                action="Mark cancelled"
                                question={cancelStaffingQuestion(item)}
                                keep={`Keep ${item.kind}`}
                                opening="danger"
                                confirming="danger"
                                disabled={busy !== null}
                                onConfirm={() => updateItem(item.id, { status: 'cancelled' })}
                              />
                            ) : (
                              <button
                                className="btn-danger px-4 text-sm"
                                type="button"
                                onClick={() => updateItem(item.id, { status: 'cancelled' })}
                                disabled={busy !== null || item.status === 'cancelled'}
                              >
                                Mark cancelled
                              </button>
                            )}
                          </div>
                        </div>
                      ) : null}
                    </article>
                  ))}
                </div>
              ) : (
                <p className="mt-3 rounded-2xl border border-dashed border-stroke-subtle bg-surface-inset p-4 text-sm leading-6 text-fg-secondary">No {label.toLowerCase()} yet.</p>
              )}
            </div>
          ))}
        </div>
      ) : null}
    </section>
  );
}
