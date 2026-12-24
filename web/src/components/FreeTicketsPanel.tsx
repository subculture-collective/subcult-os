import { useState } from 'react';
import { api, postJSON } from '../api';
import type { FreeTicketDTO } from '../domain';
import { usePanel, type PageNotices } from '../modules/panels/usePanel';
import { Button } from '../ui/Button';

const searchFrom = 6;

/** Free tickets, for the people who run the event. Shows nothing when there are none. */
export function FreeTicketsPanel({ eventId, fixed, notices }: { eventId: string; fixed: boolean; notices: PageNotices }) {
  const path = `/api/events/${eventId}/free-tickets`;
  const { data: tickets, setData, busy, change } = usePanel<FreeTicketDTO[]>({
    load: () => api<FreeTicketDTO[]>(path),
    loadError: 'Unable to load free tickets',
    notices,
  });
  const [confirming, setConfirming] = useState<string | null>(null);
  const [search, setSearch] = useState('');
  if (!tickets?.length) return null;

  const wanted = search.trim().toLowerCase();
  const shown = tickets.filter((ticket) => `${ticket.displayName ?? ''} ${ticket.email}`.toLowerCase().includes(wanted));

  function cancel({ id, displayName, email }: FreeTicketDTO) {
    void change(id, {
      request: () => postJSON(`${path}/${id}/cancel`, {}),
      done: () => setData((current) => current && current.filter((ticket) => ticket.id !== id)),
      success: () => `The ticket of ${displayName || email} is cancelled`,
      error: 'Unable to cancel this ticket',
    });
    setConfirming(null);
  }

  return (
    <section className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
      <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Guests</p>
      <h2 className="mt-2 text-2xl font-bold text-fg-primary">Free tickets</h2>
      <p className="mt-2 text-sm leading-6 text-fg-secondary">
        {fixed ? 'This event no longer changes, so its tickets stay as they are.' : 'If you cancel a ticket, its place is free again and we tell the guest by email.'}
      </p>
      {tickets.length >= searchFrom ? (
        <label className="mt-4 block space-y-2 text-sm">
          <span className="text-fg-secondary">Find a guest by name or email</span>
          <input className="field py-3" type="search" value={search} onChange={(event) => setSearch(event.target.value)} />
        </label>
      ) : null}
      {shown.length ? (
        <ul className="mt-4 max-h-[36rem] space-y-3 overflow-y-auto">
          {shown.map((ticket) => {
            const name = ticket.displayName || ticket.email;
            return (
              <li key={ticket.id} className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4 text-sm leading-6 text-fg-secondary">
                <p className="font-semibold text-fg-primary [overflow-wrap:anywhere]">{name}</p>
                {ticket.displayName ? <p className="[overflow-wrap:anywhere]">{ticket.email}</p> : null}
                {ticket.checkedInAt ? <p className="mt-1">Checked in.</p> : fixed ? null : confirming === ticket.id ? (
                  <div role="group" aria-label={`Cancel the ticket of ${name}`} className="mt-3 border-t border-stroke-subtle pt-3">
                    <p className="text-fg-primary">Cancel this ticket? The door will not let {name} in. You cannot undo this, but they can get a new ticket while there are places.</p>
                    <div className="mt-3 flex flex-wrap gap-3">
                      <Button variant="danger" disabled={busy !== null} onClick={() => cancel(ticket)}>Cancel the ticket</Button>
                      <Button variant="ghost" autoFocus onClick={() => setConfirming(null)}>Keep it</Button>
                    </div>
                  </div>
                ) : (
                  <Button variant="secondary" className="mt-3" aria-label={`Cancel the ticket of ${name}…`} busy={busy === ticket.id} disabled={busy !== null} onClick={() => setConfirming(ticket.id)}>
                    {busy === ticket.id ? 'Cancelling…' : 'Cancel ticket…'}
                  </Button>
                )}
              </li>
            );
          })}
        </ul>
      ) : <p className="mt-4 text-sm text-fg-secondary">No free ticket matches.</p>}
    </section>
  );
}
