import { api } from '../api';
import type { PaymentProblemDTO } from '../domain';
import { loadPaymentProblems } from '../modules/eventEditor/eventEditorLoaders';
import { formatMoney } from '../modules/eventEditor/eventEditorModel';
import { usePanel, type PageNotices } from '../modules/panels/usePanel';

const unmatched = 'The payment does not match the checkout we started for this ticket.';
const noTicket = 'The payment names a ticket that does not exist.';
const reasons: Record<PaymentProblemDTO['reason'], string> = {
  missing_ticket_or_session: 'The payment does not say which ticket it is for.',
  invalid_ticket: noTicket,
  unknown_ticket: noTicket,
  invalid_attempt: unmatched,
  missing_attempt: unmatched,
  unknown_attempt: unmatched,
  attempt_mismatch: unmatched,
  session_mismatch: unmatched,
  event_closed: 'The payment arrived after this event had closed.',
  payment_not_paid: 'The guest finished checkout, but Stripe had not received the money.',
  amount_mismatch: 'The amount paid is different from the ticket price.',
  currency_mismatch: 'The payment was made in a different currency from the ticket price.',
  payment_tuple_mismatch: 'A checkout expired with a different amount or currency from the ticket price.',
  ticket_not_pending: 'The ticket was no longer waiting for this payment.',
  paid_after_release: 'The payment arrived after the ticket had been released, so the guest has no ticket.',
  partly_refunded: 'Part of this payment was refunded in Stripe. The ticket is still valid for entry.',
  disputed: 'The guest disputed this payment with their bank. Respond to the dispute in Stripe.',
  refund_failed: 'A refund of this payment failed, so the guest does not have all their money back. See the ticket under Paid tickets.',
  refunded_after_close: 'This payment was refunded in Stripe after the event had closed. The ticket keeps its record.',
  account_disconnected: 'The Stripe account was disconnected while this guest was at checkout, so we could not ask whether they paid. The ticket was released. If they did pay, refund them in Stripe.',
};
const ticketStates: Record<NonNullable<PaymentProblemDTO['ticket']>['paymentStatus'], string> = {
  free: 'free ticket', pending: 'waiting for payment', paid: 'paid', cancelled: 'cancelled', refunded: 'refunded',
};

/** Payments that need someone to look at them in Stripe. Shows nothing when there are none. */
export function PaymentProblemsPanel({ eventId, notices }: { eventId: string; notices: PageNotices }) {
  const { data: problems } = usePanel<PaymentProblemDTO[]>({
    load: () => loadPaymentProblems(api, eventId),
    loadError: 'Unable to load payment problems',
    notices,
  });
  if (!problems?.length) return null;

  return (
    <section className="rounded-panel border border-status-warning/20 bg-surface-panel p-6">
      <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Needs attention</p>
      <h2 className="mt-2 text-2xl font-bold text-fg-primary">Payment problems</h2>
      <p className="mt-2 text-sm leading-6 text-fg-secondary">
        Find each payment in Stripe by its reference to decide what to do. Subcult OS does not fix these by itself.
      </p>
      <ul className="mt-4 space-y-3">
        {problems.map((problem) => (
          <li key={problem.id} className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4 text-sm leading-6 text-fg-secondary">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <p className="font-semibold text-fg-primary">{reasons[problem.reason]}</p>
              <p className="font-semibold text-fg-primary">
                {problem.amountReceivedCents !== null && problem.currency
                  ? `${formatMoney(problem.amountReceivedCents, problem.currency)} received`
                  : problem.reason === 'account_disconnected' ? 'Payment not known' : 'No money received'}
              </p>
            </div>
            <p className="mt-1">
              {problem.ticket
                ? `Ticket: ${problem.ticket.displayName || 'No name given'}, ${formatMoney(problem.ticket.amountCents, problem.ticket.currency)}, ${ticketStates[problem.ticket.paymentStatus]}`
                : 'Ticket: not known'}
            </p>
            <p className="mt-1">Received {new Date(problem.receivedAt).toLocaleString()}</p>
            <p className="mt-1 break-all">Stripe reference: {problem.id}</p>
          </li>
        ))}
      </ul>
    </section>
  );
}
