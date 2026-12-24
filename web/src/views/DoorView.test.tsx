// @vitest-environment jsdom
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import type { DoorShowDTO, DoorTicketDTO } from '../domain';
import { fakeApi, pageText, renderAt } from '../test/dom';
import { publishedEvent } from '../test/eventEditorApi';
import { DoorView } from './DoorView';

const ticket: DoorTicketDTO = { id: 'ticket-1', code: 'DOOR123', displayName: 'Door Guest', admissionEligible: true, refusal: null, status: 'reserved', checkedInAt: null, alreadyCheckedIn: false };

async function search(words: string) {
  await userEvent.type(screen.getByLabelText('Lookup or exact code'), words);
  await userEvent.click(screen.getByRole('button', { name: 'Search' }));
}

describe('door', () => {
  it('names the show', async () => {
    fakeApi({ 'GET /api/events/event-1': publishedEvent });
    renderAt('/door/event-1', <DoorView eventId="event-1" />);
    expect(await screen.findByText('Night Market')).toBeTruthy();
    expect(pageText()).toContain('The Hall');
    expect(pageText()).not.toContain('event-1');
    // The title follows in an effect, after the page is drawn.
    await waitFor(() => expect(document.title).toBe('Door: Night Market | Subcult OS'));
  });

  it('names the show to a volunteer with a link', async () => {
    const show: DoorShowDTO = { title: 'Link Night', startsAt: '2026-06-14T01:00:00Z', timeZone: 'America/Chicago', locationDisplay: 'The Barn' };
    const server = fakeApi({ 'GET /api/door-links/event-1/show': show });
    renderAt('/door-link/event-1', <DoorView eventId="event-1" doorToken="token" />);
    expect(await screen.findByText('Link Night')).toBeTruthy();
    expect(pageText()).toMatch(/Jun 13, 2026, 8:00.PM CDT · The Barn/);
    expect(server.sent('GET /api/events/event-1')).toHaveLength(0);
  });

  it('finds a guest and checks them in, without contact or payment details', async () => {
    const server = fakeApi({
      'GET /api/events/event-1/door/tickets?query=guest': [ticket],
      'POST /api/events/event-1/door/check-ins': { ...ticket, status: 'checked_in', checkedInAt: '2026-06-13T23:30:00Z' },
    });
    renderAt('/door/event-1', <DoorView eventId="event-1" />);
    await search(' guest ');
    expect(await screen.findByText('Door Guest')).toBeTruthy();
    expect(pageText()).toContain('Awaiting check-in');
    expect(pageText()).not.toContain('Payment');
    expect(pageText()).not.toContain('@');
    await userEvent.click(screen.getByRole('button', { name: /check in/i }));
    expect(await screen.findByText('Checked in — Door Guest')).toBeTruthy();
    expect(server.sent('POST /api/events/event-1/door/check-ins')).toEqual([{ code: 'DOOR123' }]);
  });

  it('says why a ticket does not give entry, and does not check it in', async () => {
    const refusal = 'This show was cancelled, so nobody can be checked in.';
    fakeApi({ 'GET /api/events/event-1/door/tickets?query=guest': [{ ...ticket, admissionEligible: false, refusal }] });
    renderAt('/door/event-1', <DoorView eventId="event-1" />);
    await search('guest');
    expect(await screen.findByText('Do not admit')).toBeTruthy();
    expect(screen.getByText(refusal)).toBeTruthy();
    expect(pageText()).toContain('1 ticket found.');
    for (const words of ['ready', 'Reserved', 'Awaiting check-in']) expect(pageText()).not.toContain(words);
    expect(screen.getByRole('button', { name: /check in/i })).toHaveProperty('disabled', true);
  });

  it('does not greet a used ticket as a new check-in', async () => {
    // Someone else checks the ticket in between the search and the press.
    const used = { ...ticket, status: 'checked_in' as const, checkedInAt: '2026-06-13T23:30:00Z', alreadyCheckedIn: true };
    fakeApi({ 'GET /api/events/event-1/door/tickets?query=guest': [ticket], 'POST /api/events/event-1/door/check-ins': used });
    renderAt('/door/event-1', <DoorView eventId="event-1" />);
    await search('guest');
    await userEvent.click(await screen.findByRole('button', { name: /check in/i }));
    expect(await screen.findByText('Already checked in — Door Guest')).toBeTruthy();
    expect(screen.getByText('Already checked in')).toBeTruthy();
  });

  it('says how to find a ticket that no longer gives entry', async () => {
    fakeApi({ 'GET /api/events/event-1/door/tickets?query=guest': [] });
    renderAt('/door/event-1', <DoorView eventId="event-1" />);
    await search('guest');
    expect(await screen.findByText(/^No matches for “guest”\. A full ticket code also finds/)).toBeTruthy();
  });

  it('asks for an event when the address has none', async () => {
    fakeApi({});
    renderAt('/door', <DoorView eventId="" />);
    await search('guest');
    expect(pageText()).toContain('No show is chosen. Open the door from the page of an event.');
  });
});
