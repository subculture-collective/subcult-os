import type { FormEvent } from 'react';
import type { EventStaffingItemDTO } from '../domain';
import type { RunOfShowFormState } from '../modules/runOfShow/runOfShowModel';
import { typedTimesNote } from '../modules/showTime/showTime';

type StaffingItemFormProps = {
  form: RunOfShowFormState;
  onChange: (form: RunOfShowFormState) => void;
  timeZone: string | null;
  heading: string;
  submit: string;
  busy: boolean;
  saving: boolean;
  onSubmit: () => void;
  /** Set for an item that exists already: its kind cannot change. */
  editing?: { note: string | null; onCancel: () => void };
};

/** The fields of a task or shift, to add one or to change it. */
export function StaffingItemForm({ form, onChange, timeZone, heading, submit, busy, saving, onSubmit, editing }: StaffingItemFormProps) {
  const set = (change: Partial<RunOfShowFormState>) => onChange({ ...form, ...change });

  return (
    <form
      aria-label={heading}
      className="mt-4 space-y-4 rounded-2xl border border-stroke-subtle bg-surface-inset p-4"
      onSubmit={(event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        onSubmit();
      }}
    >
      <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">{heading}</p>
      <div className={editing ? '' : 'grid gap-4 md:grid-cols-2'}>
        <label className="block space-y-2 text-sm">
          <span className="text-fg-secondary">Title</span>
          <input className="field py-3" value={form.title} onChange={(event) => set({ title: event.target.value })} required autoFocus={editing !== undefined} disabled={busy} />
        </label>
        {editing ? null : (
          <label className="block space-y-2 text-sm">
            <span className="text-fg-secondary">Kind</span>
            <select className="field py-3" value={form.kind} onChange={(event) => set({ kind: event.target.value as EventStaffingItemDTO['kind'] })} disabled={busy}>
              <option value="task">Task</option>
              <option value="shift">Shift</option>
            </select>
          </label>
        )}
      </div>

      <label className="block space-y-2 text-sm">
        <span className="text-fg-secondary">Operator notes</span>
        <textarea className="field min-h-28 py-3" value={form.notes} onChange={(event) => set({ notes: event.target.value })} disabled={busy} />
      </label>

      <label className="block space-y-2 text-sm">
        <span className="text-fg-secondary">Participant requirements</span>
        <textarea className="field min-h-28 py-3" value={form.participantRequirements} onChange={(event) => set({ participantRequirements: event.target.value })} disabled={busy} />
        <span className="block text-xs leading-5 text-fg-muted">Shared with the assigned person through their participant portal. Keep operator notes separate.</span>
      </label>

      <div className="grid grid-cols-[repeat(auto-fit,minmax(min(15rem,100%),1fr))] gap-4">
        <label className="block space-y-2 text-sm">
          <span className="text-fg-secondary">Starts at</span>
          <input className="field py-3" type="datetime-local" value={form.startsAt} onChange={(event) => set({ startsAt: event.target.value })} disabled={busy} />
        </label>
        <label className="block space-y-2 text-sm">
          <span className="text-fg-secondary">Ends at</span>
          <input className="field py-3" type="datetime-local" value={form.endsAt} onChange={(event) => set({ endsAt: event.target.value })} disabled={busy} />
        </label>
      </div>
      <p className="text-sm leading-6 text-fg-secondary">{typedTimesNote(timeZone)}</p>
      {editing ? <p role="status" className="text-sm font-semibold leading-6 text-fg-primary empty:hidden">{editing.note}</p> : null}

      <div className="flex flex-wrap gap-3">
        <button className="btn-primary px-4" type="submit" disabled={busy}>{saving ? 'Saving…' : submit}</button>
        {editing ? <button className="btn-secondary px-4" type="button" onClick={editing.onCancel} disabled={busy}>Stop editing</button> : null}
      </div>
    </form>
  );
}
