// @vitest-environment jsdom
import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it } from 'vitest';
import type { EventDTO, FreeTicketDTO, WorkspaceRole } from '../domain';
import { refuse, renderAt } from '../test/dom';
import { closedEvent, eventEditorApi, publishedEvent } from '../test/eventEditorApi';
import { EventEditorView } from '../views/EventEditorView';

const read = 'GET /api/events/event-1/free-tickets';
const cancel = 'POST /api/events/event-1/free-tickets/ticket-1/cancel';
const alex: FreeTicketDTO = { id: 'ticket-1', displayName: 'Alex Guest', email: 'alex@example.com', checkedInAt: null };
const blair: FreeTicketDTO = { id: 'ticket-2', displayName: null, email: 'blair@example.com', checkedInAt: '2026-06-13T23:30:00Z' };

function open(replies: Record<string, unknown> = {}, viewer: WorkspaceRole = 'owner', event: EventDTO = publishedEvent) {
  const server = eventEditorApi(event, viewer, { [read]: [alex, blair], ...replies });
  renderAt('/events/event-1', <EventEditorView eventId="event-1" />);
  return server;
}
const panel = async () => (await screen.findByRole('heading', { name: 'Free tickets' })).closest('section')!;
const start = async () => userEvent.click(within(await panel()).getByRole('button', { name: 'Cancel the ticket of Alex Guest…' }));

it('cancels a ticket only after it is confirmed', async () => {
  const server = open({ [cancel]: { ok: true } });
  await start();
  await userEvent.click(within(await panel()).getByRole('button', { name: 'Keep it' }));
  expect(server.sent(cancel)).toHaveLength(0);
  await start();
  expect(within(await panel()).getByRole('group', { name: 'Cancel the ticket of Alex Guest' }).textContent).toContain('The door will not let Alex Guest in.');
  await userEvent.click(within(await panel()).getByRole('button', { name: 'Cancel the ticket' }));
  expect(await screen.findByText('The ticket of Alex Guest is cancelled')).toBeTruthy();
  expect(server.sent(cancel)).toHaveLength(1);
  const rest = await panel();
  expect(rest.textContent).not.toContain('Alex Guest');
  expect(rest.textContent).toContain('blair@example.comChecked in.');
  expect(within(rest).queryByRole('button')).toBeNull();
});

it('keeps the ticket when the server refuses', async () => {
  open({ [cancel]: refuse(409, 'This guest is already checked in.') });
  await start();
  await userEvent.click(within(await panel()).getByRole('button', { name: 'Cancel the ticket' }));
  expect(await screen.findByText('This guest is already checked in.')).toBeTruthy();
  expect((await panel()).textContent).toContain('Alex Guest');
});

it('changes nothing after the event has closed', async () => {
  open({}, 'organizer', closedEvent);
  const closed = await panel();
  expect(closed.textContent).toContain('its tickets stay as they are');
  expect(within(closed).queryByRole('button')).toBeNull();
});

it('is only for the people who run the event', async () => {
  const server = open({}, 'finance');
  await screen.findByRole('heading', { level: 1 });
  expect(server.sent(read)).toHaveLength(0);
});
