import { useState } from 'react';
import { api, postJSON } from '../api';
import type { PaidTicketDTO, TicketRefundDTO } from '../domain';
import { formatDateTime, formatMoney } from '../modules/eventEditor/eventEditorModel';
import { usePanel, type PageNotices } from '../modules/panels/usePanel';
import { Button } from '../ui/Button';

const reasons: Record<NonNullable<TicketRefundDTO['reason']>, string> = {
  low_balance: 'The Stripe account does not hold enough money.',
  processing: 'Stripe is still processing it.',
  disputed: 'The guest disputed this payment with their bank. Respond to the dispute in Stripe.',
  already_refunded: 'Stripe says this payment was already refunded.',
  partly_refunded: 'Part of this payment was already refunded in Stripe. Refund the rest there.',
  account_disconnected: 'The Stripe account that took this payment is no longer connected. Refund the guest in that account.',
  card_unavailable: 'The guest’s card can no longer take a refund.',
  cancelled: 'It was cancelled in Stripe.',
  refused: 'Open the payment in Stripe to see why.',
};
const searchFrom = 6;

function paymentText({ amountCents, currency, paymentStatus, refund, canRefund }: PaidTicketDTO) {
  const paid = formatMoney(amountCents, currency);
  if (!refund) return paymentStatus === 'refunded' ? `${paid} refunded.` : `${paid} paid.`;
  const reason = refund.reason ? ` ${reasons[refund.reason]}` : '';
  const part = formatMoney(refund.amountCents, currency);
  switch (refund.status) {
    case 'requested': return `${paid} paid. We asked Stripe for a refund and do not know whether it was made.`;
    case 'held': return refund.amountCents < amountCents
      ? `${paid} paid. Stripe has not sent all of a ${part} refund yet.${reason} The ticket is still valid.`
      : `${paid} paid. Stripe accepted the refund but has not sent the money.${reason} The ticket stays valid until the money is sent.`;
    case 'succeeded': return `${paid} refunded, ${formatDateTime(refund.updatedAt)}.`;
    case 'partly_refunded': return `${paid} paid, and ${part} of it refunded in Stripe. The ticket is still valid. Refund the rest in Stripe.`;
    case 'failed': return `${paid} paid. The refund failed.${reason}${canRefund || refund.reason === 'disputed' ? '' : ' Stripe will not try again, so pay the guest back another way.'}${paymentStatus === 'refunded' ? ' The ticket stays cancelled.' : ' The ticket is still valid.'}`;
  }
}

/** Paid tickets and their refunds, for the people who handle money. Shows nothing when none were sold. */
export function PaidTicketsPanel({ eventId, closed, notices }: { eventId: string; closed: boolean; notices: PageNotices }) {
  const path = `/api/events/${eventId}/paid-tickets`;
  const { data: tickets, setData, busy, change } = usePanel<PaidTicketDTO[]>({
    load: () => api<PaidTicketDTO[]>(path),
    loadError: 'Unable to load paid tickets',
    notices,
  });
  const [confirming, setConfirming] = useState<string | null>(null);
  const [search, setSearch] = useState('');
  if (!tickets?.length) return null;

  const wanted = search.trim().toLowerCase();
  const shown = tickets.filter((ticket) => `${ticket.displayName ?? ''} ${ticket.email}`.toLowerCase().includes(wanted));

  function refund({ id, displayName, email }: PaidTicketDTO) {
    void change(id, {
      request: () => postJSON<PaidTicketDTO>(`${path}/${id}/refund`, {}).catch(async (caught: unknown) => {
        // The server may know more than this page does now. Without an answer, keep the list.
        const latest = await api<PaidTicketDTO[]>(path).catch(() => null);
        if (latest) setData(() => latest);
        throw caught;
      }),
      done: (updated) => {
        setData((current) => current && current.map((ticket) => (ticket.id === id ? updated : ticket)));
        notices.setMessage(`${displayName || email}: ${paymentText(updated)}`);
      },
      error: 'Unable to refund this ticket',
    });
    setConfirming(null);
  }

  return (
    <section className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
      <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Payments</p>
      <h2 className="mt-2 text-2xl font-bold text-fg-primary">Paid tickets</h2>
      <p className="mt-2 text-sm leading-6 text-fg-secondary">
        {closed
          ? 'You can still refund a guest. The event has closed, so its report and settlement do not change.'
          : 'A refund returns the whole payment to the guest’s card, cancels the ticket and puts its place back on sale.'}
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
            const status = ticket.refund?.status;
            const action = status === 'requested' ? 'Finish the refund' : status ? 'Refund again' : 'Refund';
            return (
              <li key={ticket.id} className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4 text-sm leading-6 text-fg-secondary">
                <p className="font-semibold text-fg-primary [overflow-wrap:anywhere]">{name}</p>
                {ticket.displayName ? <p className="[overflow-wrap:anywhere]">{ticket.email}</p> : null}
                <p className="mt-1">{paymentText(ticket)}{ticket.checkedInAt ? ' Checked in.' : ''}</p>
                {confirming === ticket.id ? (
                  <div role="group" aria-label={`Refund ${name}`} className="mt-3 border-t border-stroke-subtle pt-3">
                    <p className="text-fg-primary">
                      Refund {formatMoney(ticket.amountCents, ticket.currency)} to {name}? You cannot undo this, and Stripe does not return its fee.
                      {status === 'requested' ? ' If Stripe already made this refund, it does not make another. If it did not, the guest gets the money now.' : ''}
                    </p>
                    <div className="mt-3 flex flex-wrap gap-3">
                      <Button variant="danger" disabled={busy !== null} onClick={() => refund(ticket)}>Refund {formatMoney(ticket.amountCents, ticket.currency)}</Button>
                      <Button variant="ghost" autoFocus onClick={() => setConfirming(null)}>Do not refund</Button>
                    </div>
                  </div>
                ) : status === 'held' ? (
                  <Button variant="secondary" className="mt-3" aria-label={`Check the refund for ${name} with Stripe`} busy={busy === ticket.id} disabled={busy !== null} onClick={() => refund(ticket)}>
                    {busy === ticket.id ? 'Checking…' : 'Check with Stripe'}
                  </Button>
                ) : ticket.canRefund ? (
                  <Button variant="secondary" className="mt-3" aria-label={`${action}: ${name}`} busy={busy === ticket.id} disabled={busy !== null} onClick={() => setConfirming(ticket.id)}>
                    {busy === ticket.id ? 'Refunding…' : action}
                  </Button>
                ) : null}
              </li>
            );
          })}
        </ul>
      ) : <p className="mt-4 text-sm text-fg-secondary">No paid ticket matches.</p>}
    </section>
  );
}
