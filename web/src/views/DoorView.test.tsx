// @vitest-environment jsdom
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import type { DoorTicketDTO } from '../domain';
import { fakeApi, pageText, renderAt } from '../test/dom';
import { DoorView } from './DoorView';

const ticket: DoorTicketDTO = { id: 'ticket-1', code: 'DOOR123', displayName: 'Door Guest', admissionEligible: true, status: 'reserved', checkedInAt: null };

async function search(words: string) {
  await userEvent.type(screen.getByLabelText('Lookup or exact code'), words);
  await userEvent.click(screen.getByRole('button', { name: 'Search' }));
}

describe('door', () => {
  it('finds a guest and checks them in, without contact or payment details', async () => {
    const server = fakeApi({
      'GET /api/events/event-1/door/tickets?query=guest': [ticket],
      'POST /api/events/event-1/door/check-ins': { ...ticket, status: 'checked_in', checkedInAt: '2026-06-13T23:30:00Z' },
    });
    renderAt('/door/event-1', <DoorView eventId="event-1" />);
    await search(' guest ');
    expect(await screen.findByText('Door Guest')).toBeTruthy();
    expect(pageText()).toContain('Eligible');
    expect(pageText()).not.toContain('Payment');
    expect(pageText()).not.toContain('@');
    await userEvent.click(screen.getByRole('button', { name: /check in/i }));
    expect(await screen.findByText('Checked in — Door Guest')).toBeTruthy();
    expect(server.sent('POST /api/events/event-1/door/check-ins')).toEqual([{ code: 'DOOR123' }]);
  });

  it('does not check in an ineligible ticket', async () => {
    fakeApi({ 'GET /api/events/event-1/door/tickets?query=guest': [{ ...ticket, admissionEligible: false }] });
    renderAt('/door/event-1', <DoorView eventId="event-1" />);
    await search('guest');
    await screen.findByText('Not eligible');
    expect(screen.getByRole('button', { name: /check in/i })).toHaveProperty('disabled', true);
  });

  it('asks for an event when the address has none', async () => {
    fakeApi({});
    renderAt('/door', <DoorView eventId="" />);
    await search('guest');
    expect(pageText()).toContain('Missing event ID. Open Door from Staff mode.');
  });
});
