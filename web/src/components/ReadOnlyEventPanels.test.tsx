// @vitest-environment jsdom
import { screen, waitFor } from '@testing-library/react';
import { expect, it } from 'vitest';
import { heldReply, refuse, renderAt } from '../test/dom';
import { eventEditorApi, notification, participant, publishedEvent, reminder } from '../test/eventEditorApi';
import { EventEditorView } from '../views/EventEditorView';

// The roster and the two activity lists have nothing to change, so these cover
// loading, a failed load and a viewer who may not read them.
const panels = [
  ['participants', 'Participant roster', [participant], 'Alex', null],
  ['notifications', 'Notification activity', [notification], '1 queued notification', 'Loading notifications…'],
  ['reminders', 'Reminder activity', [reminder], '1 queued reminder', 'Loading reminders…'],
] as const;

function open(route: string, reply: unknown) {
  eventEditorApi(publishedEvent, 'owner', { [`GET /api/events/event-1/${route}`]: reply });
  renderAt('/events/event-1', <EventEditorView eventId="event-1" />);
}

it.each(panels)('shows %s once loaded', async (route, heading, rows, shown, waiting) => {
  const reply = heldReply();
  open(route, reply.reply);
  await screen.findByText('Load in');
  if (waiting) expect(await screen.findByText(waiting)).toBeTruthy();
  else expect(screen.queryByText(heading)).toBeNull();
  reply.send(rows);
  const panel = (await screen.findByText(heading)).closest('section')!;
  await waitFor(() => expect(panel.textContent).toContain(shown));
});

it.each(panels)('reports %s that could not be loaded', async (route, heading) => {
  open(route, refuse(500, 'could not load this panel'));
  expect(await screen.findByText('could not load this panel')).toBeTruthy();
  await waitFor(() => expect(screen.queryByText(heading)).toBeNull());
});

it.each(panels)('leaves out %s the viewer may not read', async (route, heading) => {
  open(route, refuse(403, 'forbidden'));
  await screen.findByText('Load in');
  await waitFor(() => expect(screen.queryByText(heading)).toBeNull());
  expect(screen.queryByText('You do not have access to this.')).toBeNull();
});
