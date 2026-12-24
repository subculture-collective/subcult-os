import { useState } from 'react';
import type { EventDTO } from '../domain';
import { isPostponedEvent } from '../modules/eventLifecycle/eventLifecycle';
import { formatShowTime, fromInputValue, toInputValue } from '../modules/showTime/showTime';
import { Button } from '../ui/Button';
import { TimeZoneField } from './TimeZoneField';

export interface ShowMove {
  startsAt: string;
  endsAt: string | null;
  /** Left out for an event without a zone, which gets its first one with its other details. */
  timeZone?: string;
  moveShifts: boolean;
}

/** The end that keeps the show as long as it is now. */
function sameLengthEnd({ startsAt, endsAt }: EventDTO, start: string, zone: string) {
  if (!endsAt) return '';
  try {
    const moved = Date.parse(readTime(start, startsAt, zone)) + Date.parse(endsAt) - Date.parse(startsAt);
    return toInputValue(new Date(moved).toISOString(), zone);
  } catch {
    return toInputValue(endsAt, zone);
  }
}

/** A time field holds no seconds, so one that was not changed keeps the saved time. */
function readTime(value: string, saved: string | null, zone: string) {
  return saved && value === toInputValue(saved, zone) ? saved : fromInputValue(value, zone);
}

/** The times the owner chose, or what is wrong with them. */
function readMove(event: EventDTO, start: string, end: string, zone: string): Omit<ShowMove, 'moveShifts'> | { problem: string } {
  try {
    const startsAt = readTime(start, event.startsAt, zone);
    const endsAt = end ? readTime(end, event.endsAt, zone) : null;
    if (!isPostponedEvent(event.status) && startsAt === event.startsAt && endsAt === event.endsAt && zone === (event.timeZone ?? '')) return { problem: 'The show is already at this time.' };
    if (Date.parse(startsAt) <= Date.now()) return { problem: 'Choose a start in the future.' };
    if (endsAt && Date.parse(endsAt) <= Date.parse(startsAt)) return { problem: 'The show must end after it starts.' };
    return { startsAt, endsAt, ...(zone ? { timeZone: zone } : {}) };
  } catch (caught) {
    return { problem: caught instanceof Error ? caught.message : 'Choose a valid local date and time.' };
  }
}

/** Moves a published show, or gives a postponed one its new date, once its owner has confirmed it. */
export function MoveShowPanel({ event, dirty, disabled, onMove }: { event: EventDTO; dirty: boolean; disabled: boolean; onMove: (move: ShowMove) => void }) {
  const [zone, setZone] = useState(event.timeZone ?? '');
  const [start, setStart] = useState(() => toInputValue(event.startsAt, zone));
  const [chosenEnd, setChosenEnd] = useState<string | null>(null);
  const [moveShifts, setMoveShifts] = useState(true);
  const [problem, setProblem] = useState<string | null>(null);
  const [confirming, setConfirming] = useState<ShowMove | null>(null);

  const end = chosenEnd ?? sameLengthEnd(event, start, zone);
  const postponed = isPostponedEvent(event.status);
  const action = postponed ? 'Set the new date' : 'Move the show';

  function review() {
    const move = readMove(event, start, end, zone);
    if ('problem' in move) {
      setProblem(move.problem);
      return;
    }
    setProblem(null);
    setConfirming({ ...move, moveShifts });
  }

  return (
    <section className="rounded-panel border border-stroke-subtle bg-surface-panel p-6 text-sm leading-6 text-fg-secondary">
      <h2 className="text-2xl font-bold text-fg-primary">{action}</h2>
      {confirming ? (
        <div role="group" aria-label={action} className="mt-3">
          <p className="text-fg-primary [overflow-wrap:anywhere]">
            {postponed ? `Put ${event.title} back on for ` : `Move ${event.title} from ${formatShowTime(event.startsAt, event.timeZone)} to `}{formatShowTime(confirming.startsAt, zone)}{confirming.endsAt ? `, until ${formatShowTime(confirming.endsAt, zone)}` : ''}?
          </p>
          <ul className="mt-2 list-disc space-y-1 pl-5">
            <li>Tickets stay valid{postponed ? ' and go on sale again' : ''}. {confirming.startsAt === event.startsAt ? '' : 'The public page and each ticket say what the date was before.'}</li>
            <li>{confirming.moveShifts ? 'Open shifts move by the same amount of time.' : 'Shifts keep their times.'}</li>
            <li>Listings, announcements, door links, commitments and payments do not change. Check their dates yourself.</li>
            <li>Nobody is emailed{postponed || confirming.startsAt !== event.startsAt ? ' until you ask for it' : ''}{event.pricingMode === 'free' ? '' : ', and nobody is refunded'}.</li>
          </ul>
          <div className="mt-3 flex flex-wrap gap-3">
            <Button disabled={disabled || dirty} onClick={() => onMove(confirming)}>{action}</Button>
            <Button variant="ghost" autoFocus onClick={() => setConfirming(null)}>{postponed ? 'Not yet' : 'Keep the date'}</Button>
          </div>
        </div>
      ) : (
        <form className="mt-2 space-y-3" noValidate onSubmit={(submitted) => { submitted.preventDefault(); review(); }}>
          <p>{postponed ? 'The show goes back on at the time you choose, which can be the one it had.' : 'Choose a new time.'} Tickets stay valid.</p>
          <label className="block">New start<input className="field mt-1 py-3" type="datetime-local" required value={start} onChange={(changed) => setStart(changed.target.value)} /></label>
          <label className="block">New end (optional)<input className="field mt-1 py-3" type="datetime-local" value={end} onChange={(changed) => setChosenEnd(changed.target.value)} /></label>
          {event.timeZone ? <TimeZoneField value={zone} disabled={disabled} onChange={setZone} /> : null}
          <label className="flex items-start gap-3"><input className="mt-1" type="checkbox" checked={moveShifts} onChange={(changed) => setMoveShifts(changed.target.checked)} />Move open shifts by the same amount of time</label>
          {problem ? <p role="alert" className="text-status-danger">{problem}</p> : null}
          {dirty ? <p className="text-status-warning">Save your changes before {postponed ? 'setting the new date' : 'moving the show'}.</p> : null}
          <Button variant="secondary" type="submit" disabled={disabled || dirty}>{action}…</Button>
        </form>
      )}
    </section>
  );
}
