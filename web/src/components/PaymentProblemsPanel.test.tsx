// @vitest-environment jsdom
import { screen, waitFor } from '@testing-library/react';
import { expect, it } from 'vitest';
import type { PaymentProblemDTO, WorkspaceRole } from '../domain';
import { refuse, renderAt } from '../test/dom';
import { closedEvent, eventEditorApi } from '../test/eventEditorApi';
import { EventEditorView } from '../views/EventEditorView';

const read = 'GET /api/events/event-1/payment-problems';
const late: PaymentProblemDTO = {
  id: 'evt_late', reason: 'event_closed', receivedAt: '2026-06-14T04:00:00Z', amountReceivedCents: 1500, currency: 'usd',
  ticket: { id: 'ticket-1', displayName: 'Late Guest', paymentStatus: 'cancelled', amountCents: 1500, currency: 'usd' },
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
