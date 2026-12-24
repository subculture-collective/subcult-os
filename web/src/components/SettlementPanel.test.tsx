// @vitest-environment jsdom
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it } from 'vitest';
import { heldReply, refuse, renderAt } from '../test/dom';
import { closedEvent, eventEditorApi, settlement } from '../test/eventEditorApi';
import { EventEditorView } from '../views/EventEditorView';

// These run the panel on the event page, which shows its messages.
const adjust = 'POST /api/events/event-1/settlement/adjustments';
const finalize = 'POST /api/events/event-1/settlement/finalize';
const read = 'GET /api/events/event-1/settlement';
const adjusted = {
  ...settlement, adjustmentTotalCents: 1000, netTotalCents: 4000,
  adjustments: [...settlement.adjustments, { ...settlement.adjustments[0], id: 'adjustment-2', amountCents: 1250, label: 'Bar', reason: 'Recount' }],
};

async function openPanel(replies: Record<string, unknown>) {
  const server = eventEditorApi(closedEvent, 'owner', replies);
  const page = renderAt('/events/event-1', <EventEditorView eventId="event-1" />);
  const panel = (await screen.findByText('Settlement closeout')).closest('section')!;
  await within(panel).findByRole('button', { name: 'Finalize settlement…' });
  return { server, page, panel };
}

async function confirmFinalize(panel: HTMLElement) {
  await userEvent.click(within(panel).getByRole('button', { name: 'Finalize settlement…' }));
  await userEvent.click(within(panel).getByRole('button', { name: 'Finalize settlement' }));
}

async function fill(panel: HTMLElement) {
  await userEvent.type(within(panel).getByLabelText('Amount in USD'), '12.50');
  await userEvent.type(within(panel).getByLabelText('Label'), 'Bar');
  await userEvent.type(within(panel).getByLabelText('Reason'), 'Recount');
}

it('adds an adjustment once, shows the new totals and clears the form', async () => {
  const reply = heldReply();
  const { server, panel } = await openPanel({ [adjust]: reply.reply });
  await fill(panel);
  const form = within(panel).getByLabelText('Reason').closest('form')!;
  form.requestSubmit();
  form.requestSubmit();
  expect(await within(panel).findByRole('button', { name: 'Saving…' })).toHaveProperty('disabled', true);
  expect(within(panel).getByRole('button', { name: 'Finalize settlement…' })).toHaveProperty('disabled', true);

  reply.send(adjusted);
  expect(await within(panel).findByText('Bar')).toBeTruthy();
  expect(panel.textContent).toContain('$40.00 USD');
  expect(within(panel).getByLabelText('Amount in USD')).toHaveProperty('value', '');
  expect(screen.getByText('Added the adjustment. The net total is $40.00 USD.').getAttribute('role')).toBe('status');
  expect(server.sent(adjust)).toEqual([{ amountCents: 1250, label: 'Bar', reason: 'Recount' }]);
});

it('keeps the form after a failed save, and saves on a second try', async () => {
  const { server, panel } = await openPanel({ [adjust]: refuse(500, 'could not add adjustment') });
  await fill(panel);
  await userEvent.click(within(panel).getByRole('button', { name: 'Add adjustment' }));
  expect(await screen.findByText('could not add adjustment')).toBeTruthy();
  expect(within(panel).getByLabelText('Amount in USD')).toHaveProperty('value', '12.50');
  expect(panel.textContent).toContain('$27.50 USD');

  server.routes[adjust] = adjusted;
  await userEvent.click(within(panel).getByRole('button', { name: 'Add adjustment' }));
  expect(await within(panel).findByText('Bar')).toBeTruthy();
  expect(screen.queryByText('could not add adjustment')).toBeNull();
});

it('locks the panel once the settlement is finalized', async () => {
  const { server, panel } = await openPanel({ [finalize]: { ...settlement, status: 'finalized', finalizedAt: '2026-06-14T03:30:00Z', finalizedByPersonId: 'person-1', finalizedByName: 'Rae' } });
  expect(panel.textContent).toContain('Added by Mina on ');
  await userEvent.click(within(panel).getByRole('button', { name: 'Finalize settlement…' }));
  expect(panel.textContent).toContain('Finalize the settlement with a net total of $27.50 USD? Nobody can add an adjustment after that, and you cannot undo this.');
  await userEvent.click(within(panel).getByRole('button', { name: 'Not yet' }));
  expect(document.activeElement).toBe(within(panel).getByRole('button', { name: 'Finalize settlement…' }));
  expect(server.sent(finalize)).toHaveLength(0);

  await confirmFinalize(panel);
  expect(await screen.findByText('Settlement finalized')).toBeTruthy();
  expect(panel.textContent).toMatch(/Finalized on .+ by Rae\./);
  expect(within(panel).getByText('Settlement locked')).toBeTruthy();
  expect(within(panel).queryByRole('button', { name: 'Add adjustment' })).toBeNull();
});

it('drops the settlement when a change shows that access was lost', async () => {
  const { server, panel } = await openPanel({ [finalize]: refuse(403, 'forbidden') });
  server.routes[read] = refuse(403, 'forbidden');
  await confirmFinalize(panel);
  expect(await screen.findByText('Financial closeout details require an owner or finance workspace role.')).toBeTruthy();
  expect(screen.queryByText('Settlement closeout')).toBeNull();
});

it('reports a settlement that could not be loaded', async () => {
  eventEditorApi(closedEvent, 'owner', { [read]: refuse(500, 'could not load settlement') });
  renderAt('/events/event-1', <EventEditorView eventId="event-1" />);
  expect(await screen.findByText('could not load settlement')).toBeTruthy();
  expect(screen.queryByText('Settlement closeout')).toBeNull();
});

it.each([
  ['a reply', { ...settlement, status: 'finalized' }],
  ['a refusal', refuse(500, 'could not finalize settlement')],
])('ignores %s for an event that is no longer open', async (_, late) => {
  const reply = heldReply();
  const other = { ...closedEvent, id: 'event-2', title: 'Next Market' };
  const { page, panel } = await openPanel({
    [finalize]: reply.reply,
    'GET /api/events/event-2': other,
    'GET /api/events/event-2/settlement': { ...settlement, id: 'settlement-2', eventId: 'event-2', netTotalCents: 9900 },
  });
  await confirmFinalize(panel);
  page.rerender(<EventEditorView eventId="event-2" />);
  await screen.findByText('$99.00 USD');

  reply.send(late);
  await new Promise((resolve) => setTimeout(resolve, 20));
  await waitFor(() => expect(screen.getByText('$99.00 USD')).toBeTruthy());
  expect(screen.getByRole('button', { name: 'Finalize settlement…' })).toHaveProperty('disabled', false);
  expect(screen.queryByText('Settlement finalized')).toBeNull();
  expect(screen.queryByText('could not finalize settlement')).toBeNull();
});
