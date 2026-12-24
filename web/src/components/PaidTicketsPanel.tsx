import { useState } from 'react';
import { ApiError, api, postJSON } from '../api';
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
const everyone = 'everyone';
const stopped = 'The connection failed before everyone was refunded. Start again to refund the rest.';
// How long after a cancellation a checkout that was open then can still turn into a paid ticket.
const latePaymentMs = 15 * 60 * 1000;

function count(tickets: number) {
  return `${tickets} ${tickets === 1 ? 'ticket' : 'tickets'}`;
}

// A refund that failed at the card leaves the ticket cancelled, but the guest has no money back.
function isRefunded({ paymentStatus, refund }: PaidTicketDTO) {
  return refund ? refund.status === 'succeeded' || refund.status === 'paid_back' : paymentStatus === 'refunded';
}

function totalPaid(tickets: PaidTicketDTO[]) {
  const totals = new Map<string, number>();
  for (const { amountCents, currency } of tickets) totals.set(currency, (totals.get(currency) ?? 0) + amountCents);
  return [...totals].map(([currency, cents]) => formatMoney(cents, currency)).join(' and ');
}

function paymentText({ amountCents, currency, paymentStatus, refund, canRefund }: PaidTicketDTO, showCancelled: boolean) {
  // Once the show is off, no ticket gets anyone in.
  const ticketIs = (text: string) => (showCancelled ? '' : ` The ticket ${text}`);
  const paid = formatMoney(amountCents, currency);
  if (!refund) return paymentStatus === 'refunded' ? `${paid} refunded.` : `${paid} paid.`;
  const reason = refund.reason ? ` ${reasons[refund.reason]}` : '';
  const part = formatMoney(refund.amountCents, currency);
  switch (refund.status) {
    case 'requested': return `${paid} paid. We asked Stripe for a refund and do not know whether it was made.`;
    case 'held': return refund.amountCents < amountCents
      ? `${paid} paid. Stripe has not sent all of a ${part} refund yet.${reason}${ticketIs('is still valid.')}`
      : `${paid} paid. Stripe accepted the refund but has not sent the money.${reason}${ticketIs('stays valid until the money is sent.')}`;
    case 'succeeded': return `${paid} refunded, ${formatDateTime(refund.updatedAt)}.`;
    case 'paid_back': return `${paid} paid. Marked as paid back outside Stripe, ${formatDateTime(refund.updatedAt)}.`;
    case 'partly_refunded': return `${paid} paid, and ${part} of it refunded in Stripe.${ticketIs('is still valid.')} Refund the rest in Stripe.`;
    case 'failed': return `${paid} paid. The refund failed.${reason}${canRefund || refund.reason === 'disputed' ? '' : ' Stripe will not try again, so pay the guest back another way.'}${ticketIs(paymentStatus === 'refunded' ? 'stays cancelled.' : 'is still valid.')}`;
  }
}

/**
 * Paid tickets and their refunds, for the people who handle money. Shows nothing when none
 * were sold, except on a cancelled show that sold tickets: there it says that nobody has paid.
 */
export function PaidTicketsPanel({ eventId, paid, cancelledAt, closed, notices }: { eventId: string; paid: boolean; cancelledAt: string | null; closed: boolean; notices: PageNotices }) {
  const path = `/api/events/${eventId}/paid-tickets`;
  const { data: tickets, setData, busy, change } = usePanel<PaidTicketDTO[]>({
    load: () => api<PaidTicketDTO[]>(path),
    loadError: 'Unable to load paid tickets',
    notices,
  });
  const [confirming, setConfirming] = useState<string | null>(null);
  const [search, setSearch] = useState('');
  const [progress, setProgress] = useState('');
  if (!tickets || (!tickets.length && !(paid && cancelledAt))) return null;

  const wanted = search.trim().toLowerCase();
  const shown = tickets.filter((ticket) => `${ticket.displayName ?? ''} ${ticket.email}`.toLowerCase().includes(wanted));

  const due = tickets.filter((ticket) => ticket.canRefund);

  function show(updated: PaidTicketDTO) {
    setData((current) => current && current.map((ticket) => (ticket.id === updated.id ? updated : ticket)));
  }

  // One request per ticket, so a refusal stops only its own refund and starting again
  // continues with the tickets that are left.
  function refundEveryone() {
    void change(everyone, {
      request: async () => {
        for (const [index, { id }] of due.entries()) {
          setProgress(`Refunding ${index + 1} of ${due.length}…`);
          try {
            show(await postJSON<PaidTicketDTO>(`${path}/${id}/refund`, {}));
          } catch (caught) {
            // These two are about this ticket. Anything else would stop the next one too.
            if (caught instanceof ApiError && (caught.status === 409 || caught.status === 502)) continue;
            // Some refunds may have been made, so show where things stand. Without an answer, keep the list.
            const latest = await api<PaidTicketDTO[]>(path).catch(() => null);
            if (latest) setData(() => latest);
            throw caught instanceof ApiError ? caught : new Error(stopped);
          }
        }
        return api<PaidTicketDTO[]>(path).catch(() => { throw new Error('Everyone’s refund was sent, but the list could not be loaded again. Reload this page to see the result.'); });
      },
      done: (latest) => {
        setData(() => latest);
        const asked = latest.filter((ticket) => due.some(({ id }) => id === ticket.id));
        const sent = asked.filter(isRefunded).length;
        const held = asked.filter((ticket) => ticket.refund?.status === 'held').length;
        const left = asked.length - sent - held;
        notices.setMessage([
          `Refunded ${sent} of ${count(asked.length)}.`,
          held ? `Stripe has accepted ${held} more but has not sent the money.` : '',
          left ? `${left} still ${left === 1 ? 'needs' : 'need'} attention. The list says why.` : '',
        ].filter(Boolean).join(' '));
      },
      error: stopped,
    });
    setConfirming(null);
  }

  function settle({ id, displayName, email }: PaidTicketDTO, action: 'refund' | 'paid-back') {
    void change(id, {
      request: () => postJSON<PaidTicketDTO>(`${path}/${id}/${action}`, {}).catch(async (caught: unknown) => {
        // The server may know more than this page does now. Without an answer, keep the list.
        const latest = await api<PaidTicketDTO[]>(path).catch(() => null);
        if (latest) setData(() => latest);
        throw caught;
      }),
      done: (updated) => {
        show(updated);
        notices.setMessage(`${displayName || email}: ${paymentText(updated, cancelledAt !== null)}`);
      },
      error: action === 'refund' ? 'Unable to refund this ticket' : 'Unable to mark this guest as paid back',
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
          : `A refund returns the whole payment to the guest’s card${cancelledAt ? ' and cancels the ticket' : ', cancels the ticket and puts its place back on sale'}.`}
      </p>
      {cancelledAt ? (
        <div className="mt-4 rounded-2xl border border-stroke-subtle bg-surface-inset p-4 text-sm leading-6 text-fg-secondary">
          <p className="font-semibold text-fg-primary">{tickets.length ? `${tickets.filter(isRefunded).length} of ${count(tickets.length)} refunded` : 'No guest has paid, so there is nothing to refund.'}</p>
          {Date.now() - Date.parse(cancelledAt) < latePaymentMs ? <p>A guest who was paying when you cancelled can still appear here. Reload this page in 15 minutes to check.</p> : null}
          {confirming === everyone ? (
            <div role="group" aria-label="Refund everyone" className="mt-3 border-t border-stroke-subtle pt-3">
              <p className="text-fg-primary">
                Refund {totalPaid(due)} for {count(due.length)}? You cannot undo this, and Stripe does not return its fees.
                Keep this page open until it finishes. If it stops, start it again: no ticket is refunded twice.
              </p>
              <div className="mt-3 flex flex-wrap gap-3">
                <Button variant="danger" disabled={busy !== null} onClick={refundEveryone}>Refund {totalPaid(due)}</Button>
                <Button variant="ghost" autoFocus onClick={() => setConfirming(null)}>Do not refund</Button>
              </div>
            </div>
          ) : busy === everyone ? <p role="status" className="mt-3 text-fg-primary">{progress}</p>
            : due.length ? <Button variant="danger" className="mt-3" disabled={busy !== null} onClick={() => setConfirming(everyone)}>Refund everyone…</Button>
              : null}
        </div>
      ) : null}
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
                <p className="mt-1">{paymentText(ticket, cancelledAt !== null)}{ticket.checkedInAt ? ' Checked in.' : ''}</p>
                {confirming === ticket.id && ticket.canMarkPaidBack ? (
                  <div role="group" aria-label={`Mark ${name} as paid back`} className="mt-3 border-t border-stroke-subtle pt-3">
                    <p className="text-fg-primary">
                      Did you pay {formatMoney(ticket.amountCents, ticket.currency)} back to {name}? This only records it. It sends no money, and you cannot undo it.
                      {ticket.paymentStatus === 'paid' && !cancelledAt ? ' It cancels the ticket and puts its place back on sale.' : ''}
                    </p>
                    <div className="mt-3 flex flex-wrap gap-3">
                      <Button variant="danger" disabled={busy !== null} onClick={() => settle(ticket, 'paid-back')}>Mark as paid back</Button>
                      <Button variant="ghost" autoFocus onClick={() => setConfirming(null)}>Not yet</Button>
                    </div>
                  </div>
                ) : confirming === ticket.id ? (
                  <div role="group" aria-label={`Refund ${name}`} className="mt-3 border-t border-stroke-subtle pt-3">
                    <p className="text-fg-primary">
                      Refund {formatMoney(ticket.amountCents, ticket.currency)} to {name}? You cannot undo this, and Stripe does not return its fee.
                      {status === 'requested' ? ' If Stripe already made this refund, it does not make another. If it did not, the guest gets the money now.' : ''}
                    </p>
                    <div className="mt-3 flex flex-wrap gap-3">
                      <Button variant="danger" disabled={busy !== null} onClick={() => settle(ticket, 'refund')}>Refund {formatMoney(ticket.amountCents, ticket.currency)}</Button>
                      <Button variant="ghost" autoFocus onClick={() => setConfirming(null)}>Do not refund</Button>
                    </div>
                  </div>
                ) : status === 'held' ? (
                  <Button variant="secondary" className="mt-3" aria-label={`Check with Stripe: refund for ${name}`} busy={busy === ticket.id} disabled={busy !== null} onClick={() => settle(ticket, 'refund')}>
                    {busy === ticket.id ? 'Checking…' : 'Check with Stripe'}
                  </Button>
                ) : ticket.canMarkPaidBack ? (
                  <Button variant="secondary" className="mt-3" aria-label={`I paid this guest back: ${name}`} busy={busy === ticket.id} disabled={busy !== null} onClick={() => setConfirming(ticket.id)}>
                    {busy === ticket.id ? 'Saving…' : 'I paid this guest back'}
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
      ) : tickets.length ? <p className="mt-4 text-sm text-fg-secondary">No paid ticket matches.</p> : null}
    </section>
  );
}
