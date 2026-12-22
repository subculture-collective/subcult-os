// @vitest-environment jsdom
import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it } from 'vitest';
import type { MoneySummaryDraftDTO, PublicMoneySummaryDTO, WorkspaceRole } from '../domain';
import { refuse, renderAt } from '../test/dom';
import { closedEvent, eventEditorApi, settlement } from '../test/eventEditorApi';
import { EventEditorView } from '../views/EventEditorView';

// These run the panel on the event page, which shows its messages.
const read = 'GET /api/events/event-1/money-summary';
const preview = 'POST /api/events/event-1/money-summary/preview';
const publish = 'PUT /api/events/event-1/money-summary';
const withdraw = 'DELETE /api/events/event-1/money-summary';
const summary: PublicMoneySummaryDTO = {
  currencies: [{ currency: 'usd', in: [{ category: 'tickets', amountCents: 3000 }], out: [{ category: 'performers', amountCents: 2000 }], inCents: 3000, outCents: 2000, remainderCents: 1000 }],
  remainder: 'next_show', publishedAt: '2026-06-15T18:00:00Z', outOfDate: false,
};
const draft: MoneySummaryDraftDTO = {
  entries: [
    { key: 'tickets', label: 'Paid tickets', direction: 'income', amountCents: 3000, currency: 'usd', category: 'tickets' },
    { key: 'payment:1', label: 'Alex the drummer', direction: 'expense', amountCents: 2000, currency: 'usd', category: 'other_costs' },
  ],
  unpaid: [{ currency: 'usd', amountCents: 500 }], remainder: 'unspecified', revision: 'first', settlementFinalizedAt: '2026-06-14T04:00:00Z', published: null,
};

async function openPanel(replies: Record<string, unknown>, viewer: WorkspaceRole = 'owner') {
  const server = eventEditorApi(closedEvent, viewer, { 'GET /api/events/event-1/settlement': { ...settlement, status: 'finalized' }, [read]: draft, ...replies });
  renderAt('/events/event-1', <EventEditorView eventId="event-1" />);
  return { server, panel: (await screen.findByText('Public money summary')).closest('section')! };
}
const press = async (panel: HTMLElement, name: string) => userEvent.click(await within(panel).findByRole('button', { name }));

it('stays off until someone previews and publishes it', async () => {
  const { server, panel } = await openPanel({ [preview]: summary, [publish]: { ...draft, remainder: 'next_show', published: summary } });
  expect(panel.textContent).toContain('Off. If you publish one');
  await press(panel, 'Prepare a summary');
  await userEvent.selectOptions(await within(panel).findByLabelText(/Alex the drummer/), 'Performers');
  await userEvent.selectOptions(within(panel).getByLabelText(/left over/), 'Kept for the next show');
  expect(panel.textContent).toContain('Bills of $5.00 USD are not recorded as paid');
  expect(panel.textContent).toContain('Performers holds one payment');
  expect(within(panel).queryByRole('button', { name: 'Publish' })).toBeNull();

  await press(panel, 'Preview');
  const shown = (await within(panel).findByText('What the public will see')).parentElement!;
  expect(shown.textContent).toContain('Performers$20.00 USD');
  expect(shown.textContent).not.toContain('Alex');
  await press(panel, 'Publish');
  expect(await screen.findByText('Money summary published')).toBeTruthy();
  expect(panel.textContent).toContain('Public since');
  const choices = { revision: 'first', remainder: 'next_show', categories: { tickets: 'tickets', 'payment:1': 'performers' } };
  expect([server.sent(preview), server.sent(publish)]).toEqual([[choices], [choices]]);
});

it('asks for a new preview after a change, and keeps the choices when the figures are reloaded', async () => {
  const { server, panel } = await openPanel({ [preview]: summary, [publish]: refuse(409, 'the figures changed; check them again before publishing') });
  await press(panel, 'Prepare a summary');
  await press(panel, 'Preview');
  await userEvent.selectOptions(await within(panel).findByLabelText(/Alex the drummer/), 'Performers');
  expect(within(panel).queryByText('What the public will see')).toBeNull();
  await press(panel, 'Preview');
  await press(panel, 'Publish');
  expect(await screen.findByText('the figures changed; check them again before publishing')).toBeTruthy();
  server.routes[read] = { ...draft, revision: 'second' };
  await press(panel, 'Reload figures');
  expect(await within(panel).findByLabelText(/Alex the drummer/)).toHaveProperty('value', 'performers');
  await press(panel, 'Preview');
  expect(server.sent(preview).at(-1)).toMatchObject({ revision: 'second', categories: { 'payment:1': 'performers' } });
});

it('warns about an out-of-date summary and withdraws it', async () => {
  const { panel } = await openPanel({ [read]: { ...draft, published: { ...summary, outOfDate: true } }, [withdraw]: { ok: true } });
  expect(await within(panel).findByText(/Your records changed after you published this/)).toBeTruthy();
  await press(panel, 'Withdraw');
  expect(await screen.findByText('Money summary withdrawn')).toBeTruthy();
  expect(panel.textContent).toContain('Off. If you publish one');
  expect(within(panel).queryByRole('button', { name: 'Withdraw' })).toBeNull();
});

it('is not offered before the settlement is final', async () => {
  const server = eventEditorApi(closedEvent, 'owner');
  renderAt('/events/event-1', <EventEditorView eventId="event-1" />);
  await screen.findByText('Settlement closeout');
  expect(screen.queryByText('Public money summary')).toBeNull();
  expect(server.sent(read)).toEqual([]);
});
