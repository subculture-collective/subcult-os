// @vitest-environment jsdom
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it } from 'vitest';
import type { PaymentProblemDTO, WorkspaceRole } from '../domain';
import { refuse, renderAt } from '../test/dom';
import { closedEvent, eventEditorApi } from '../test/eventEditorApi';
import { EventEditorView } from '../views/EventEditorView';

const read = 'GET /api/events/event-1/payment-problems';
const late: PaymentProblemDTO = {
  id: 'evt_late', reason: 'event_closed', receivedAt: '2026-06-14T04:00:00Z', amountReceivedCents: 1500, currency: 'usd',
  ticket: { id: 'ticket-1', displayName: 'Late Guest', paymentStatus: 'cancelled', amountCents: 1500, currency: 'usd' },
  handledAt: null, handledBy: null,
};

function open(reply: unknown, viewer: WorkspaceRole = 'owner') {
  const server = eventEditorApi(closedEvent, viewer, { [read]: reply });
  renderAt('/events/event-1', <EventEditorView eventId="event-1" />);
  return server;
}

it('says what went wrong, how much was received and for which ticket', async () => {
  open([late, { ...late, id: 'evt_unpaid', reason: 'unknown_ticket', amountReceivedCents: null, currency: null, ticket: null }]);
  const text = (await screen.findByRole('heading', { name: 'Payment problems' })).closest('section')!.textContent;
  expect(text).toContain('The payment arrived after this event had closed.');
  expect(text).toContain('$15.00 USD received');
  expect(text).toContain('Ticket: Late Guest, $15.00 USD, cancelled');
  expect(text).toContain('Stripe reference: evt_late');
  expect(text).toContain('No money received');
  expect(text).toContain('Ticket: not known');
});

it('does not claim to know about a payment it could not ask for', async () => {
  open([{ ...late, reason: 'account_disconnected', amountReceivedCents: null, currency: null }]);
  const text = (await screen.findByRole('heading', { name: 'Payment problems' })).closest('section')!.textContent;
  expect(text).toContain('The ticket was released.');
  expect(text).toContain('Payment not known');
  expect(text).not.toContain('No money received');
});

it('folds a problem away once it is handled, and can put it back', async () => {
  const handled = { ...late, handledAt: '2026-06-15T18:00:00Z', handledBy: 'Rae' };
  const dispute = { ...late, id: 'evt_dispute', reason: 'disputed' as const };
  const route = 'POST /api/events/event-1/payment-problems/evt_late/handled';
  const server = open([late, dispute]);
  server.routes[route] = [handled, dispute];
  const panel = (await screen.findByRole('heading', { name: 'Payment problems' })).closest('section')!;
  await userEvent.click(within(panel).getByRole('button', { name: 'Mark as handled', description: 'Stripe reference: evt_late' }));
  const fold = (await within(panel).findByText('Handled (1)')).closest('details')!;
  expect(fold.textContent).toContain('Handled by Rae on');
  expect(fold.textContent).not.toContain('evt_dispute');
  expect(panel.textContent).toContain('Needs attention');
  expect(document.activeElement).toBe(within(panel).getByRole('heading', { name: 'Payment problems' }));

  server.routes[route] = [{ ...late, handledAt: null, handledBy: null }, dispute];
  await userEvent.click(within(fold).getByText('Handled (1)'));
  await userEvent.click(within(fold).getByRole('button', { name: 'Put back' }));
  await waitFor(() => expect(within(panel).queryByText('Handled (1)')).toBeNull());
  expect(server.sent(route)).toEqual([{ handled: true }, { handled: false }]);
});

it('does not ask for attention when everything is handled', async () => {
  open([{ ...late, handledAt: '2026-06-15T18:00:00Z', handledBy: null }]);
  const text = (await screen.findByRole('heading', { name: 'Payment problems' })).closest('section')!.textContent;
  expect(text).toContain('Every problem has been marked as handled.');
  expect(text).not.toContain('Needs attention');
});

it('stays out of the way when there are no problems', async () => {
  const server = open([]);
  await screen.findByText('Settlement closeout');
  await waitFor(() => expect(server.sent(read)).toHaveLength(1));
  expect(screen.queryByText('Payment problems')).toBeNull();
});

it('says so when the list cannot be loaded', async () => {
  open(refuse(500, 'could not load payment problems'));
  expect(await screen.findByText('could not load payment problems')).toBeTruthy();
});

it.each(['organizer', 'crew'] as const)('is not requested for %s', async (viewer) => {
  const server = open([late], viewer);
  await screen.findAllByText('Night Market');
  await waitFor(() => expect(server.sent('GET /api/workspaces/workspace-1')).not.toHaveLength(0));
  expect(server.sent(read)).toHaveLength(0);
  expect(screen.queryByText('Payment problems')).toBeNull();
});
