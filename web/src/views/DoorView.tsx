import { useEffect, useState } from 'react';
import type { FormEvent } from 'react';
import { api, postJSON } from '../api';
import { doorLinkRequest } from '../modules/tickets/doorLink';
import type { DoorShowDTO, DoorTicketDTO } from '../domain';
import { formatShowTime } from '../modules/showTime/showTime';
import { usePageTitle } from '../pageTitle';
import {
  publicCardClass,
  publicEyebrowClass,
  publicMutedTextClass,
  publicPageInnerClass,
  publicPageShellClass,
  publicPrimaryButtonClass,
  publicSecondaryButtonClass,
} from '../modules/publicUi/publicUi';
import {
  doorCheckInButtonLabel,
  ticketJourneyDoorState,
  ticketJourneyDoorStatusCopy,
} from '../modules/tickets/ticketJourney';

function formatHumanTime(value: string | null) {
  if (!value) {
    return 'Not checked in yet';
  }

  const timestamp = new Date(value);

  if (Number.isNaN(timestamp.getTime())) {
    return value;
  }

  return new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(timestamp);
}

function noticeClassName(kind: 'neutral' | 'success' | 'error') {
  if (kind === 'success') {
    return 'border-status-success/20 bg-status-surface-success text-status-success';
  }

  if (kind === 'error') {
    return 'border-status-danger/20 bg-status-surface-danger text-status-danger';
  }

  return 'border-stroke-subtle bg-surface-panel text-fg-secondary';
}

const doorCardClasses = {
  neutral: 'border-stroke-subtle bg-surface-inset text-fg-primary',
  success: 'border-status-success/20 bg-status-surface-success text-status-success',
  warning: 'border-status-warning/20 bg-status-surface-warning text-status-warning',
  danger: 'border-status-danger/20 bg-status-surface-danger text-status-danger',
};

export function DoorView({ eventId, doorToken }: { eventId: string; doorToken?: string }) {
  const [show, setShow] = useState<DoorShowDTO | null>(null);
  const [query, setQuery] = useState('');
  const [results, setResults] = useState<DoorTicketDTO[]>([]);
  const [loading, setLoading] = useState(false);
  const [checkingIn, setCheckingIn] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<{ kind: 'neutral' | 'success' | 'error'; text: string } | null>(null);

  usePageTitle(show && `Door: ${show.title}`);

  useEffect(() => {
    if (!eventId) return;
    let cancelled = false;
    // Without the name of the show the page still works.
    void (doorToken ? doorLinkRequest<DoorShowDTO>(eventId, doorToken, 'show') : api<DoorShowDTO>(`/api/events/${eventId}`)).then((loaded) => { if (!cancelled) setShow(loaded); }, () => undefined);
    return () => { cancelled = true; };
  }, [doorToken, eventId]);

  function handleClear() {
    setQuery('');
    setResults([]);
    setLoading(false);
    setCheckingIn(null);
    setError(null);
    setNotice({ kind: 'neutral', text: 'Ready for the next guest.' });
  }

  async function handleSearch(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const trimmedQuery = query.trim();

    setError(null);
    setNotice(null);

    if (!trimmedQuery || (doorToken && trimmedQuery.length < 3)) {
      setLoading(false);
      setNotice({ kind: 'neutral', text: doorToken ? 'Type at least three characters of a name, or the full ticket code.' : 'Type an email, name, or exact ticket code.' });
      return;
    }

    if (!eventId) {
      setLoading(false);
      setError('No show is chosen. Open the door from the page of an event.');
      return;
    }

    setQuery(trimmedQuery);
    setLoading(true);

    try {
      const loaded = doorToken
        ? await doorLinkRequest<DoorTicketDTO[]>(eventId, doorToken, `tickets?query=${encodeURIComponent(trimmedQuery)}`)
        : await api<DoorTicketDTO[]>(`/api/events/${eventId}/door/tickets?query=${encodeURIComponent(trimmedQuery)}`);
      setResults(loaded);
      setNotice({
        kind: 'neutral',
        text: loaded.length === 0
          ? `No matches for “${trimmedQuery}”. A full ticket code also finds a ticket that no longer gives entry, and says why.`
          : `${loaded.length} ticket${loaded.length === 1 ? '' : 's'} found.`,
      });
    } catch (caught) {
      setResults([]);
      setError(caught instanceof Error ? caught.message : 'Unable to search tickets');
    } finally {
      setLoading(false);
    }
  }

  async function handleCheckIn(ticket: DoorTicketDTO) {
    if (!eventId) {
      setError('No show is chosen. Open the door from the page of an event.');
      return;
    }

    setCheckingIn(ticket.id);
    setError(null);
    setNotice(null);

    try {
      const updated = doorToken
        ? await doorLinkRequest<DoorTicketDTO>(eventId, doorToken, 'check-ins', { ticketId: ticket.id })
        : await postJSON<DoorTicketDTO>(`/api/events/${eventId}/door/check-ins`, { code: ticket.code });
      setResults((current) => {
        const next = current.map((currentTicket) => (currentTicket.id === updated.id ? updated : currentTicket));
        return next.some((currentTicket) => currentTicket.id === updated.id) ? next : [updated, ...next];
      });
      const attendee = updated.displayName ?? 'Guest';
      setNotice(updated.alreadyCheckedIn ? { kind: 'error', text: `Already checked in — ${attendee}` } : { kind: 'success', text: `Checked in — ${attendee}` });
    } catch (caught) {
      setResults([]);
      setError(caught instanceof Error ? caught.message : 'Unable to check in ticket');
    } finally {
      setCheckingIn(null);
    }
  }

  return (
    <main className={publicPageShellClass}>
      <section className={`${publicPageInnerClass} max-w-3xl`}>
        <header className="rounded-hero border border-stroke-subtle bg-surface-panel p-6">
          <p className={publicEyebrowClass}>Door Mode</p>
          <h1 className="mt-2 text-4xl font-bold text-fg-primary">Guest List</h1>
          <p className={`mt-2 ${publicMutedTextClass}`}>{doorToken ? 'Search by name (at least three characters) or full ticket code. This link admits guests for this event only.' : 'Search by name, email or ticket code.'}</p>

          {show ? (
            <div className="mt-4 rounded-2xl bg-surface-inset px-4 py-3 text-sm text-fg-secondary [overflow-wrap:anywhere]">
              <p className="font-bold text-fg-primary">{show.title}</p>
              <p className="mt-1">{formatShowTime(show.startsAt, show.timeZone)} · {show.locationDisplay}</p>
            </div>
          ) : null}
          {eventId ? null : <p className="mt-4 text-sm text-status-danger">No show is chosen. Open the door from the page of an event.</p>}
        </header>

        <form className={publicCardClass} onSubmit={handleSearch}>
          <label className="block space-y-2 text-sm">
            <span className="font-bold text-fg-primary">Lookup or exact code</span>
            <input
              className="field door-input py-4 text-base"
              type="search"
              autoComplete="off"
              value={query}
              onChange={(event) => setQuery(event.target.value)}
              placeholder={doorToken ? "Name or full ticket code" : "Name, email, or ticket code"}
            />
          </label>

          <div className="mt-3 grid gap-2 sm:grid-cols-2">
            <button
              className={`door-action ${publicPrimaryButtonClass} min-h-14 text-base`}
              type="submit"
              disabled={loading || checkingIn !== null}
            >
              {loading ? 'Searching…' : 'Search'}
            </button>
            <button
              className={`door-action ${publicSecondaryButtonClass} min-h-14 text-base`}
              type="button"
              onClick={handleClear}
              disabled={loading || checkingIn !== null}
            >
              Reset
            </button>
          </div>

          <p className="mt-3 text-xs leading-5 text-fg-muted">{doorToken ? 'Up to 20 matches. Refine the name or use the full code. Guest details are not saved on this device.' : 'A full ticket code returns one guest. A name or email may return several.'}</p>
        </form>

        {error ? <p role="alert" className="border border-status-danger/20 bg-status-surface-danger px-4 py-3 text-sm font-bold text-status-danger">{error}</p> : null}
        {notice ? (
          <p className={`border px-4 py-3 text-sm ${noticeClassName(notice.kind)}`} aria-live="polite">
            {notice.text}
          </p>
        ) : null}

        <div className="space-y-3">
          {results.length === 0 ? <p className={`${publicCardClass} ${publicMutedTextClass}`}>Results show here.</p> : null}

          {results.map((ticket) => (
            <article key={ticket.id} className={publicCardClass}>
              <div className={`border px-4 py-4 ${doorCardClasses[ticketJourneyDoorState(ticket).tone]}`}>
                <p className={publicEyebrowClass}>Status</p>
                <p className="mt-2 text-2xl font-bold tracking-[-0.03em]">{ticketJourneyDoorState(ticket).label}</p>
                <p className="mt-3 text-base text-fg-secondary">{ticket.refusal ?? ticketJourneyDoorStatusCopy(ticket.status, formatHumanTime(ticket.checkedInAt))}</p>
              </div>

              <div className="mt-4 space-y-3">
                <div>
                  <p className="text-2xl font-bold tracking-[-0.03em] text-fg-primary">{ticket.displayName ?? 'Guest'}</p>
                </div>

                {ticket.code ? <div className="rounded-2xl bg-surface-inset px-4 py-4">
                  <p className={publicEyebrowClass}>Code</p>
                  <p className="mt-2 break-words font-mono text-lg font-bold tracking-[0.08em] text-fg-primary sm:text-xl">{ticket.code}</p>
                </div> : null}

                <div className="rounded-2xl bg-surface-inset px-4 py-3 text-sm text-fg-secondary">
                  <p className={publicEyebrowClass}>Checked in</p>
                  <p className="mt-2 font-medium text-fg-primary">{formatHumanTime(ticket.checkedInAt)}</p>
                </div>
              </div>

              <button
                className={`door-action mt-4 w-full ${publicPrimaryButtonClass} min-h-14 text-base`}
                type="button"
                onClick={() => handleCheckIn(ticket)}
                disabled={loading || checkingIn !== null || ticket.status === 'checked_in' || !ticket.admissionEligible}
              >
                {doorCheckInButtonLabel(checkingIn === ticket.id, ticket.status === 'checked_in')}
              </button>
            </article>
          ))}
        </div>
      </section>
    </main>
  );
}
