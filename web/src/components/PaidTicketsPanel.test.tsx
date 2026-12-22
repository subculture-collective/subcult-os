// @vitest-environment jsdom
import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { expect, it } from 'vitest';
import type { EventDTO, PaidTicketDTO, TicketRefundDTO, WorkspaceRole } from '../domain';
import { heldReply, refuse, renderAt } from '../test/dom';
import { closedEvent, eventEditorApi, publishedEvent } from '../test/eventEditorApi';
import { EventEditorView } from '../views/EventEditorView';

const read = 'GET /api/events/event-1/paid-tickets';
const send = 'POST /api/events/event-1/paid-tickets/ticket-1/refund';
const alex: PaidTicketDTO = { id: 'ticket-1', displayName: 'Alex Guest', email: 'alex@example.com', amountCents: 1500, currency: 'usd', paymentStatus: 'paid', checkedInAt: null, refund: null, canRefund: true };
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
  fireEvent.click((await row('Alex Guest')).getByRole('button', { name: 'Check the refund for Alex Guest with Stripe' }));
  await waitFor(async () => expect((await row('Alex Guest')).queryByRole('button')).toBeNull());
  expect(server.sent(send)).toHaveLength(1);
});

it.each<[string, Partial<PaidTicketDTO>, string]>([
  ['a refund from before refunds were kept', { paymentStatus: 'refunded' }, '$15.00 USD refunded.'],
  ['a partial refund', { refund: refund('partly_refunded', null, 500) }, '$5.00 USD of it refunded in Stripe. The ticket is still valid.'],
  ['a partial refund that has not been sent', { refund: refund('held', 'processing', 500) }, 'Stripe has not sent all of a $5.00 USD refund yet.'],
  ['a refund that a dispute stopped', { refund: refund('failed', 'disputed') }, 'The refund failed. The guest disputed this payment with their bank. Respond to the dispute in Stripe. The ticket is still valid.'],
  ['a refund that the card did not take', { paymentStatus: 'refunded', refund: refund('failed', 'card_unavailable') }, 'pay the guest back another way. The ticket stays cancelled.'],
])('explains %s and offers no refund', async (_, ticket, text) => {
  open([{ ...alex, ...ticket, canRefund: false }]);
  expect((await panel()).textContent).toContain(text);
  expect((await row('Alex Guest')).queryByRole('button', { name: /refund:/i })).toBeNull();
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
