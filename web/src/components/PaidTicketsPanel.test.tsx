// @vitest-environment jsdom
import { cleanup, fireEvent, screen, waitFor, within } from '@testing-library/react';
import { expect, it } from 'vitest';
import type { EventDTO, PaidTicketDTO, TicketRefundDTO, WorkspaceRole } from '../domain';
import { heldReply, refuse, renderAt } from '../test/dom';
import { cancelledEvent, closedEvent, eventEditorApi, publishedEvent } from '../test/eventEditorApi';
import { EventEditorView } from '../views/EventEditorView';

const read = 'GET /api/events/event-1/paid-tickets';
const send = 'POST /api/events/event-1/paid-tickets/ticket-1/refund';
const alex: PaidTicketDTO = { id: 'ticket-1', displayName: 'Alex Guest', email: 'alex@example.com', amountCents: 1500, currency: 'usd', paymentStatus: 'paid', checkedInAt: null, refund: null, canRefund: true, canMarkPaidBack: false };
const refunded: PaidTicketDTO = { ...alex, paymentStatus: 'refunded', refund: refund('succeeded'), canRefund: false };
const blair: PaidTicketDTO = { ...alex, id: 'ticket-2', displayName: null, email: 'blair@example.com', checkedInAt: '2026-06-13T23:30:00Z' };

function refund(status: TicketRefundDTO['status'], reason: TicketRefundDTO['reason'] = null, amountCents = 1500): TicketRefundDTO {
  return { status, reason, amountCents, updatedAt: '2026-06-13T20:00:00Z' };
}

function open(tickets: unknown, replies: Record<string, unknown> = {}, viewer: WorkspaceRole = 'owner', event: EventDTO = publishedEvent) {
  const server = eventEditorApi(event, viewer, { [read]: tickets, ...replies });
  renderAt('/events/event-1', <EventEditorView eventId="event-1" />);
  return server;
}

async function panel() {
  return (await screen.findByRole('heading', { name: 'Paid tickets' })).closest('section')!;
}
async function row(name: string) {
  return within((await within(await panel()).findByText(name)).closest('li')!);
}

it('refunds a ticket only after the amount and the guest are confirmed', async () => {
  const server = open([alex, blair], { [send]: refunded });
  fireEvent.click((await row('Alex Guest')).getByRole('button', { name: 'Refund: Alex Guest' }));
  const question = (await row('Alex Guest')).getByRole('group', { name: 'Refund Alex Guest' });
  expect(question.textContent).toContain('Refund $15.00 USD to Alex Guest?');

  fireEvent.click(within(question).getByRole('button', { name: 'Do not refund' }));
  expect((await row('Alex Guest')).queryByRole('group')).toBeNull();
  expect(server.sent(send)).toHaveLength(0);

  fireEvent.click((await row('Alex Guest')).getByRole('button', { name: 'Refund: Alex Guest' }));
  fireEvent.click((await row('Alex Guest')).getByRole('button', { name: 'Refund $15.00 USD' }));
  await waitFor(async () => expect((await row('Alex Guest')).getByText(/\$15\.00 USD refunded/)).toBeTruthy());
  expect((await row('Alex Guest')).queryByRole('button')).toBeNull();
  expect((await row('blair@example.com')).getByText('$15.00 USD paid. Checked in.')).toBeTruthy();
  expect(server.sent(send)).toHaveLength(1);
});

it('sends one refund however often the button is pressed', async () => {
  const answer = heldReply<PaidTicketDTO>();
  const server = open([alex, blair], { [send]: answer.reply });
  fireEvent.click((await row('Alex Guest')).getByRole('button'));
  const confirm = (await row('Alex Guest')).getByRole('button', { name: 'Refund $15.00 USD' });
  fireEvent.click(confirm);
  fireEvent.click(confirm);
  expect((await row('Alex Guest')).getByRole<HTMLButtonElement>('button').disabled).toBe(true);
  expect((await row('blair@example.com')).getByRole<HTMLButtonElement>('button').disabled).toBe(true);
  answer.send(refunded);
  await waitFor(async () => expect((await row('Alex Guest')).queryByRole('button')).toBeNull());
  expect(server.sent(send)).toHaveLength(1);
});

it.each([
  [502, 'Stripe did not answer', { refund: refund('requested') }, 'do not know whether it was made', 'Finish the refund: Alex Guest'],
  [409, 'The guest disputed this payment', { refund: refund('failed', 'disputed') }, 'Respond to the dispute in Stripe. The ticket is still valid.', 'Refund again: Alex Guest'],
])('shows what became of a refund after a %i', async (status, error, after, text, button) => {
  let tickets = [alex];
  open(() => tickets, { [send]: () => { tickets = [{ ...alex, ...after }]; return refuse(status, error); } });
  fireEvent.click((await row('Alex Guest')).getByRole('button'));
  fireEvent.click((await row('Alex Guest')).getByRole('button', { name: 'Refund $15.00 USD' }));
  expect(await screen.findByText(error)).toBeTruthy();
  await waitFor(async () => expect((await panel()).textContent).toContain(text));
  expect((await row('Alex Guest')).getByRole('button', { name: button })).toBeTruthy();
});

it('confirms before it finishes a refund that may not exist yet', async () => {
  const server = open([{ ...alex, refund: refund('requested') }], { [send]: refunded });
  fireEvent.click((await row('Alex Guest')).getByRole('button', { name: 'Finish the refund: Alex Guest' }));
  expect((await row('Alex Guest')).getByRole('group').textContent).toContain('If it did not, the guest gets the money now.');
  expect(server.sent(send)).toHaveLength(0);
});

it('keeps the list when it cannot be loaded again after a failure', async () => {
  let loads = 0;
  open(() => (loads++ ? refuse(500, 'could not load paid tickets') : [alex]), { [send]: refuse(502, 'Stripe did not answer') });
  fireEvent.click((await row('Alex Guest')).getByRole('button'));
  fireEvent.click((await row('Alex Guest')).getByRole('button', { name: 'Refund $15.00 USD' }));
  expect(await screen.findByText('Stripe did not answer')).toBeTruthy();
  expect((await row('Alex Guest')).getByText('$15.00 USD paid.')).toBeTruthy();
});

it('asks Stripe about a refund it still holds, without confirming again', async () => {
  const server = open([{ ...alex, refund: refund('held', 'low_balance'), canRefund: false }], { [send]: refunded });
  expect((await row('Alex Guest')).getByText(/does not hold enough money\. The ticket stays valid/)).toBeTruthy();
  fireEvent.click((await row('Alex Guest')).getByRole('button', { name: 'Check with Stripe: refund for Alex Guest' }));
  await waitFor(async () => expect((await row('Alex Guest')).queryByRole('button')).toBeNull());
  expect(server.sent(send)).toHaveLength(1);
});

it.each<[string, Partial<PaidTicketDTO>, string]>([
  ['a refund from before refunds were kept', { paymentStatus: 'refunded' }, '$15.00 USD refunded.'],
  ['a partial refund', { refund: refund('partly_refunded', null, 500) }, '$5.00 USD of it refunded in Stripe. The ticket is still valid.'],
  ['a partial refund that has not been sent', { refund: refund('held', 'processing', 500) }, 'Stripe has not sent all of a $5.00 USD refund yet.'],
  ['a refund that a dispute stopped', { refund: refund('failed', 'disputed') }, 'The refund failed. The guest disputed this payment with their bank. Respond to the dispute in Stripe. The ticket is still valid.'],
  ['a guest who was paid back outside Stripe', { paymentStatus: 'refunded', refund: refund('paid_back') }, '$15.00 USD paid. Marked as paid back outside Stripe, '],
  ['a refund that the card did not take', { paymentStatus: 'refunded', refund: refund('failed', 'card_unavailable') }, 'pay the guest back another way. The ticket stays cancelled.'],
])('explains %s and offers no refund', async (_, ticket, text) => {
  open([{ ...alex, ...ticket, canRefund: false }]);
  expect((await panel()).textContent).toContain(text);
  expect((await row('Alex Guest')).queryByRole('button', { name: /refund:/i })).toBeNull();
});

it('records that a guest was paid back another way only after it is confirmed', async () => {
  const mark = 'POST /api/events/event-1/paid-tickets/ticket-1/paid-back';
  const failed: PaidTicketDTO = { ...alex, refund: refund('failed', 'low_balance'), canRefund: false, canMarkPaidBack: true };
  const server = open([failed], { [mark]: { ...failed, paymentStatus: 'refunded', refund: refund('paid_back'), canMarkPaidBack: false } });
  fireEvent.click((await row('Alex Guest')).getByRole('button', { name: 'I paid this guest back: Alex Guest' }));
  const question = (await row('Alex Guest')).getByRole('group', { name: 'Mark Alex Guest as paid back' });
  expect(question.textContent).toBe('Did you pay $15.00 USD back to Alex Guest? This only records it. It sends no money, and you cannot undo it. It cancels the ticket and puts its place back on sale.Mark as paid backNot yet');
  fireEvent.click(within(question).getByRole('button', { name: 'Not yet' }));
  expect(server.sent(mark)).toHaveLength(0);

  fireEvent.click((await row('Alex Guest')).getByRole('button', { name: 'I paid this guest back: Alex Guest' }));
  fireEvent.click((await row('Alex Guest')).getByRole('button', { name: 'Mark as paid back' }));
  await waitFor(async () => expect((await row('Alex Guest')).getByText(/Marked as paid back outside Stripe/)).toBeTruthy());
  expect((await row('Alex Guest')).queryByRole('button')).toBeNull();
  expect(server.sent(mark)).toHaveLength(1);
  expect(server.sent(send)).toHaveLength(0);
});

it('does not promise a place on sale when the ticket is cancelled already', async () => {
  const failed: PaidTicketDTO = { ...alex, paymentStatus: 'refunded', refund: refund('failed', 'card_unavailable'), canRefund: false, canMarkPaidBack: true };
  open([failed, { ...alex, id: 'ticket-3', displayName: 'Casey Guest', paymentStatus: 'refunded', refund: refund('paid_back'), canRefund: false }], {}, 'owner', cancelledEvent);
  expect((await panel()).textContent).toContain('1 of 2 tickets refunded');
  fireEvent.click((await row('Alex Guest')).getByRole('button', { name: 'I paid this guest back: Alex Guest' }));
  expect((await row('Alex Guest')).getByRole('group').textContent).not.toContain('back on sale');
});

it('finds a guest in a long list', async () => {
  open([alex, ...Array.from({ length: 6 }, (_, index) => ({ ...blair, id: `more-${index}`, email: `guest${index}@example.com` }))]);
  fireEvent.change(within(await panel()).getByRole('searchbox', { name: 'Find a guest by name or email' }), { target: { value: 'ALEX@' } });
  expect(within(await panel()).getAllByRole('listitem')).toHaveLength(1);
  fireEvent.change(within(await panel()).getByRole('searchbox'), { target: { value: 'nobody' } });
  expect((await panel()).textContent).toContain('No paid ticket matches.');
});

it('says that a closed event keeps its report', async () => {
  open([alex], {}, 'finance', closedEvent);
  expect((await panel()).textContent).toContain('its report and settlement do not change');
});

it('stays out of the way when nothing was sold', async () => {
  const server = open([]);
  await waitFor(() => expect(server.sent(read)).toHaveLength(1));
  expect(screen.queryByText('Paid tickets')).toBeNull();
});

it.each(['organizer', 'crew'] as const)('is not requested for %s', async (viewer) => {
  const server = open([alex], {}, viewer);
  await screen.findAllByText('Night Market');
  await waitFor(() => expect(server.sent('GET /api/workspaces/workspace-1')).not.toHaveLength(0));
  expect(server.sent(read)).toHaveLength(0);
});

const sendBlair = 'POST /api/events/event-1/paid-tickets/ticket-2/refund';
const blairRefunded: PaidTicketDTO = { ...blair, paymentStatus: 'refunded', refund: refund('succeeded'), canRefund: false };
const casey: PaidTicketDTO = { ...refunded, id: 'ticket-3', displayName: 'Casey Guest' };

async function refundEveryone(total: string) {
  fireEvent.click(within(await panel()).getByRole('button', { name: 'Refund everyone…' }));
  const question = within(await panel()).getByRole('group', { name: 'Refund everyone' });
  fireEvent.click(within(question).getByRole('button', { name: `Refund ${total}` }));
}

it('refunds everyone who is owed money once the show is cancelled and the total is confirmed', async () => {
  const first = heldReply<PaidTicketDTO>();
  let tickets = [alex, blair, casey];
  const server = open(() => tickets, { [send]: first.reply, [sendBlair]: () => { tickets = [refunded, blairRefunded, casey]; return blairRefunded; } }, 'finance', cancelledEvent);
  expect((await panel()).textContent).toContain('1 of 3 tickets refunded');
  fireEvent.click(within(await panel()).getByRole('button', { name: 'Refund everyone…' }));
  const question = within(await panel()).getByRole('group', { name: 'Refund everyone' });
  expect(question.textContent).toContain('Refund $30.00 USD for 2 tickets? You cannot undo this, and Stripe does not return its fees.');
  fireEvent.click(within(question).getByRole('button', { name: 'Do not refund' }));
  expect(server.sent(send)).toHaveLength(0);

  await refundEveryone('$30.00 USD');
  expect((await within(await panel()).findByRole('status')).textContent).toBe('Refunding 1 of 2…');
  expect(server.sent(sendBlair)).toHaveLength(0);
  first.send(refunded);
  expect(await screen.findByText('Refunded 2 of 2 tickets.')).toBeTruthy();
  expect((await panel()).textContent).toContain('3 of 3 tickets refunded');
  expect(within(await panel()).queryByRole('button')).toBeNull();
  expect([server.sent(send), server.sent(sendBlair)].map((calls) => calls.length)).toEqual([1, 1]);
});

it.each([
  [409, refund('failed', 'disputed')],
  [502, refund('requested')],
])('goes on to the next guest after a %i, and can start again', async (status, after) => {
  let tickets = [alex, blair];
  const server = open(() => tickets, {
    [send]: () => { tickets = [{ ...alex, refund: after }, blair]; return refuse(status, 'Stripe refused'); },
    [sendBlair]: () => { tickets = [tickets[0]!, blairRefunded]; return blairRefunded; },
  }, 'owner', cancelledEvent);
  await refundEveryone('$30.00 USD');
  expect(await screen.findByText('Refunded 1 of 2 tickets. 1 still needs attention. The list says why.')).toBeTruthy();

  server.routes[send] = () => { tickets = [refunded, blairRefunded]; return refunded; };
  await refundEveryone('$15.00 USD');
  expect(await screen.findByText('Refunded 1 of 1 ticket.')).toBeTruthy();
  expect(server.sent(sendBlair)).toHaveLength(1);
});

it('says which refunds Stripe still holds', async () => {
  let tickets = [alex];
  const held: PaidTicketDTO = { ...alex, refund: refund('held', 'low_balance'), canRefund: false };
  open(() => tickets, { [send]: () => { tickets = [held]; return held; } }, 'owner', cancelledEvent);
  await refundEveryone('$15.00 USD');
  expect(await screen.findByText('Refunded 0 of 1 ticket. Stripe has accepted 1 more but has not sent the money.')).toBeTruthy();
  expect((await row('Alex Guest')).getByText('$15.00 USD paid. Stripe accepted the refund but has not sent the money. The Stripe account does not hold enough money.')).toBeTruthy();
});

it('stops when every refund would fail the same way', async () => {
  const server = open([alex, blair], { [send]: refuse(503, 'Payments are not configured') }, 'owner', cancelledEvent);
  await refundEveryone('$30.00 USD');
  expect(await screen.findByText('Payments are not configured')).toBeTruthy();
  expect(server.sent(sendBlair)).toHaveLength(0);
  expect(within(await panel()).getByRole('button', { name: 'Refund everyone…' })).toBeTruthy();
});

it('shows what was refunded when the connection fails halfway', async () => {
  let tickets = [alex, blair];
  const server = open(() => tickets, {
    [send]: () => { tickets = [refunded, blair]; return refunded; },
    [sendBlair]: () => { throw new TypeError('Failed to fetch'); },
  }, 'owner', cancelledEvent);
  await refundEveryone('$30.00 USD');
  expect(await screen.findByText('The connection failed before everyone was refunded. Start again to refund the rest.')).toBeTruthy();
  expect((await panel()).textContent).toContain('1 of 2 tickets refunded');

  server.routes[sendBlair] = () => { tickets = [refunded, blairRefunded]; return blairRefunded; };
  await refundEveryone('$15.00 USD');
  expect(await screen.findByText('Refunded 1 of 1 ticket.')).toBeTruthy();
});

it('says that nobody has paid for a cancelled show, because a late payment can still arrive', async () => {
  open([], {}, 'owner', { ...cancelledEvent, cancelledAt: new Date().toISOString() });
  expect((await panel()).textContent).toContain('No guest has paid, so there is nothing to refund.');
  expect((await panel()).textContent).toContain('Reload this page in 15 minutes');
  expect(within(await panel()).queryByRole('button')).toBeNull();
});

it('does not count a refund that never reached the card', async () => {
  open([{ ...alex, paymentStatus: 'refunded', refund: refund('failed', 'card_unavailable'), canRefund: false }], {}, 'owner', cancelledEvent);
  expect((await panel()).textContent).toContain('0 of 1 ticket refunded');
  expect(within(await panel()).queryByRole('button')).toBeNull();
});

it('offers to refund everyone after a cancelled show has closed, and never for one that goes ahead', async () => {
  open([alex], {}, 'owner', { ...closedEvent, cancelledAt: cancelledEvent.cancelledAt });
  expect(within(await panel()).getByRole('button', { name: 'Refund everyone…' })).toBeTruthy();
  cleanup();
  open([alex], {}, 'owner', closedEvent);
  await panel();
  expect(screen.queryByRole('button', { name: 'Refund everyone…' })).toBeNull();
});
