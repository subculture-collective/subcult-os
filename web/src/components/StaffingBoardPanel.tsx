import { useState, type FormEvent } from 'react';
import { api, patchJSON, postJSON } from '../api';
import type { EventRoleDTO, EventStaffingItemDTO } from '../domain';
import { loadEventEditorStaffing } from '../modules/eventEditor/eventEditorLoaders';
import { buildStaffingCounts, buildStaffingGroups } from '../modules/eventEditor/eventEditorModel';
import { fromInputValue } from '../modules/showTime/showTime';
import { usePanel, type PageNotices } from '../modules/panels/usePanel';
import {
  buildCreateRunOfShowPayload,
  buildUpdateRunOfShowPayload,
  cancelStaffingQuestion,
  editRunOfShowForm,
  editedStaffingTimes,
  emptyRunOfShowForm,
  isRunOfShowTimeRangeValid,
  movedStaffingNote,
  reopenedStaffingStatus,
  sortRunOfShowItems,
  staffingKindLabel,
  staffingStatusLabel,
  staffingWindowLabel,
  type RunOfShowFormState,
  type RunOfShowUpdatePayload,
} from '../modules/runOfShow/runOfShowModel';
import { ConfirmAction } from '../ui/ConfirmAction';
import { StaffingItemForm } from './StaffingItemForm';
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
  const [editing, setEditing] = useState<{ id: string; form: RunOfShowFormState } | null>(null);
  // The focus goes back to the button that opened the form.
  const [edited, setEdited] = useState<string | null>(null);

  if (!loading && !board) return null;
  const counts = buildStaffingCounts(board);

  function replaceItem(updated: EventStaffingItemDTO) {
    setBoard((current) => sortRunOfShowItems((current ?? []).map((item) => (item.id === updated.id ? updated : item))));
  }

  /** Refuses an end before the start. */
  function inOrder(startsAt: string | null, endsAt: string | null): [string | null, string | null] {
    if (!isRunOfShowTimeRangeValid(startsAt, endsAt)) throw new Error('The end is before the start.');
    return [startsAt, endsAt];
  }

  function createItem() {
    if (!form.title.trim()) {
      notices.setError('title is required');
      return;
    }
    void change('new', {
      request: async () => postJSON<EventStaffingItemDTO>(`/api/events/${eventId}/staffing`, buildCreateRunOfShowPayload(form, ...inOrder(
        form.startsAt ? fromInputValue(form.startsAt, timeZone) : null,
        form.endsAt ? fromInputValue(form.endsAt, timeZone) : null,
      ))),
      done: (created) => {
        setBoard((current) => sortRunOfShowItems([...(current ?? []), created]));
        setForm(emptyRunOfShowForm());
      },
      success: (created) => `Added ${created.title}.`,
      error: 'Unable to create staffing item',
    });
  }

  function updateItem(itemId: string, payload: Record<string, unknown> | (() => RunOfShowUpdatePayload), done?: () => void) {
    void change(itemId, {
      request: async () => patchJSON<EventStaffingItemDTO>(`/api/events/${eventId}/staffing/${itemId}`, typeof payload === 'function' ? payload() : payload),
      done: (updated) => {
        replaceItem(updated);
        done?.();
        onChanged();
      },
      success: (updated) => `Updated ${updated.title}.`,
      error: 'Unable to update staffing item',
    });
  }

  function stopEditing(itemId: string) {
    setEditing(null);
    setEdited(itemId);
  }

  function saveItem(item: EventStaffingItemDTO, typed: RunOfShowFormState) {
    if (!typed.title.trim()) {
      notices.setError('title is required');
      return;
    }
    updateItem(item.id, () => {
      const { startsAt, endsAt } = editedStaffingTimes(typed, item, timeZone);
      return buildUpdateRunOfShowPayload(typed, ...inOrder(startsAt, endsAt));
    }, () => stopEditing(item.id));
  }

  /** Says who is told about the times in the form, unless they cannot be read yet. */
  function movedNote(item: EventStaffingItemDTO, typed: RunOfShowFormState) {
    try {
      const { startsAt, endsAt } = editedStaffingTimes(typed, item, timeZone);
      return movedStaffingNote(item, startsAt, endsAt);
    } catch {
      return null;
    }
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
      <p className="mt-2 text-sm leading-6 text-fg-secondary">Track tasks and shifts, then assign them to workspace members or accepted participants. People get an email when they get or lose a place on one that is still to come, and when it moves to another time.</p>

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
        <StaffingItemForm form={form} onChange={setForm} timeZone={timeZone} heading="Add staffing item" submit="Add staffing item" busy={busy !== null} saving={busy === 'new'} onSubmit={createItem} />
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
                    <article key={item.id} aria-label={item.title} className="rounded-2xl border border-stroke-subtle bg-surface-panel p-4">
                      <div className="flex flex-wrap items-start justify-between gap-3">
                        <div>
                          <p className="text-sm font-semibold text-fg-primary">{item.title}</p>
                          <p className="mt-1 text-sm leading-6 text-fg-secondary">{item.notes || 'No operator notes yet.'}</p>
                          {item.participantRequirements ? <p className="mt-1 text-sm leading-6 text-fg-secondary">Participant requirements: {item.participantRequirements}</p> : null}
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

                      {canManage && editing?.id === item.id ? (
                        <StaffingItemForm
                          form={editing.form}
                          onChange={(typed) => setEditing({ id: item.id, form: typed })}
                          timeZone={timeZone}
                          heading={`Edit ${item.title}`}
                          submit="Save changes"
                          busy={busy !== null}
                          saving={busy === item.id}
                          onSubmit={() => saveItem(item, editing.form)}
                          editing={{ note: movedNote(item, editing.form), onCancel: () => stopEditing(item.id) }}
                        />
                      ) : canManage ? (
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
                            <button className="btn-secondary px-4" type="button" autoFocus={edited === item.id} onClick={() => setEditing({ id: item.id, form: editRunOfShowForm(item, timeZone) })} disabled={busy !== null}>
                              Edit
                            </button>
                            <button
                              className="btn-secondary px-4"
                              type="button"
                              onClick={() => updateItem(item.id, { clearAssignee: true })}
                              disabled={busy !== null || (!item.assignedPersonId && !item.assignedApplicationId)}
                            >
                              Clear assignee
                            </button>
                            {item.status === 'completed' || item.status === 'cancelled' ? (
                              <button className="btn-secondary px-4" type="button" onClick={() => updateItem(item.id, { status: reopenedStaffingStatus(item) })} disabled={busy !== null}>
                                Open again
                              </button>
                            ) : (
                              <button className="btn-primary px-4" type="button" onClick={() => updateItem(item.id, { status: 'completed' })} disabled={busy !== null}>
                                Mark completed
                              </button>
                            )}
                            {item.status === 'cancelled' ? null : item.filledCount > 0 ? (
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
                                disabled={busy !== null}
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
