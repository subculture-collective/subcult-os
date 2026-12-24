// @vitest-environment jsdom
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import type { EventFinanceLineDTO } from '../domain';
import { fakeApi, heldReply, pageText, refuse, renderAt } from '../test/dom';
import { EventFinanceLinesPanel } from './EventFinanceLinesPanel';

const read = 'GET /api/events/event-a/finance-lines';
const save = 'POST /api/events/event-a/finance-lines';
const line: EventFinanceLineDTO = {
  id: 'line-a', eventId: 'event-a', entryType: 'payable', direction: 'expense', amountCents: 8000, currency: 'usd', label: 'Private venue obligation',
  reason: 'Private agreement', createdByPersonId: 'owner-a', createdByName: 'Rae', createdAt: '2026-09-30T00:00:00Z',
};

function open(replies: Record<string, unknown>) {
  const server = fakeApi(replies);
  renderAt('/events/event-a', <EventFinanceLinesPanel eventId="event-a" allowed />);
  return server;
}

describe('finance ledger', () => {
  it('shows and requests nothing without finance permission', () => {
    const server = fakeApi({});
    const { container } = renderAt('/events/event-a', <EventFinanceLinesPanel eventId="event-a" allowed={false} />);
    expect(container.textContent).toBe('');
    expect(server.sent(read)).toHaveLength(0);
  });

  it('makes no claim about the ledger while loading', async () => {
    const held = heldReply<EventFinanceLineDTO[]>();
    open({ [read]: held.reply });
    expect(pageText()).toContain('Loading private ledger');
    expect(document.querySelector('form')).toBeNull();
    expect(pageText()).not.toContain('No current finance lines');
    expect(pageText()).not.toContain('No finance history');
    held.send([]);
    await screen.findByRole('button', { name: 'Record line' });
    expect(pageText()).toContain('No current finance lines');
    expect(pageText()).toContain('No finance history');
    expect(pageText()).toContain('do not send, execute, or confirm a provider payment');
  });

  it('offers a refresh instead of a form when the ledger is refused', async () => {
    const server = open({ [read]: refuse(403, 'Finance access is unavailable.') });
    const refresh = await screen.findByRole('button', { name: 'Refresh ledger' });
    expect(screen.getByRole('status').textContent).toBe('Finance access is unavailable.');
    expect(document.querySelector('form')).toBeNull();
    server.routes[read] = [line];
    await userEvent.click(refresh);
    expect(await screen.findByRole('button', { name: 'Record line' })).toBeTruthy();
  });

  it('says who recorded a line, what it corrects and what it pays', async () => {
    const corrected: EventFinanceLineDTO = { ...line, id: 'line-b', amountCents: 7500, correctsLineId: 'line-a', createdByName: null };
    const paid: EventFinanceLineDTO = { ...line, id: 'line-c', entryType: 'actual_payment', label: 'Cash', payableLineId: 'line-a' };
    open({ [read]: [line, corrected, paid] });
    await screen.findByRole('button', { name: 'Record line' });
    expect(pageText()).toContain('Recorded by Rae on ');
    expect(pageText()).toContain('Recorded by someone without a name on ');
    expect(pageText()).toContain('Corrects Private venue obligation · USD 80.00');
    expect(pageText()).toContain('Paid towards Private venue obligation · USD 80.00');
    for (const raw of ['owner-a', 'line-a', '2026-09-30T00:00:00Z']) expect(pageText()).not.toContain(raw);
  });

  it('adds a recorded line to the totals and the history', async () => {
    const created: EventFinanceLineDTO = { ...line, id: 'line-b', entryType: 'budget', amountCents: 1250, label: 'Posters', reason: 'Print run' };
    const server = open({ [read]: [line], [save]: created });
    await screen.findByRole('button', { name: 'Record line' });
    expect(pageText()).toContain('USD 80.00');
    expect(pageText()).toContain('Private agreement');
    expect(pageText()).not.toContain('No finance history');
    await userEvent.type(screen.getByLabelText('Amount'), '12.50');
    await userEvent.type(screen.getByLabelText('Label'), 'Posters');
    await userEvent.type(screen.getByLabelText('Reason'), 'Print run');
    await userEvent.click(screen.getByRole('button', { name: 'Record line' }));
    await waitFor(() => expect(screen.getByRole('status').textContent).toBe('Recorded manually. This does not execute or confirm a provider payment.'));
    expect(pageText()).toContain('USD 12.50');
    expect(server.sent(save)).toEqual([expect.objectContaining({ entryType: 'budget', amountCents: 1250, currency: 'usd', label: 'Posters', requestKey: expect.any(String) })]);
  });
});
