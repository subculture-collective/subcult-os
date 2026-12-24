// @vitest-environment jsdom
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it } from 'vitest';
import { heldReply, refuse, renderAt } from '../test/dom';
import { closedEvent, eventEditorApi, publishedEvent, report } from '../test/eventEditorApi';
import { EventEditorView } from '../views/EventEditorView';

// These run the panel on the event page, which shows its messages. A refused
// report is in EventEditorView.test.tsx, with the settlement.
const read = 'GET /api/events/event-1/report';
const close = 'POST /api/events/event-1/end-of-night';

it('appears once the report has loaded', async () => {
  const reply = heldReply();
  eventEditorApi(closedEvent, 'owner', { [read]: reply.reply });
  renderAt('/events/event-1', <EventEditorView eventId="event-1" />);
  await screen.findByText('Staffing board');
  expect(screen.queryByText('Report summary')).toBeNull();
  reply.send(report);
  expect(await screen.findByText('Report summary')).toBeTruthy();
});

it('says why the report is missing, and loads it on a second try', async () => {
  const server = eventEditorApi(closedEvent, 'owner', { [read]: refuse(500, 'could not load report') });
  renderAt('/events/event-1', <EventEditorView eventId="event-1" />);
  expect(await screen.findByText('Report could not be loaded: could not load report')).toBeTruthy();
  expect(screen.queryByText('Report summary')).toBeNull();
  server.routes[read] = report;
  await userEvent.click(screen.getByRole('button', { name: 'Retry report' }));
  expect(await screen.findByText('Report summary')).toBeTruthy();
  expect(screen.queryByText(/Report could not be loaded/)).toBeNull();
});

it('shows the closeout panels when the night ends', async () => {
  const closed = eventEditorApi(closedEvent, 'owner').routes;
  const server = eventEditorApi(publishedEvent, 'owner', {
    ...closed, 'GET /api/events/event-1': publishedEvent, [close]: report,
  });
  renderAt('/events/event-1', <EventEditorView eventId="event-1" />);
  await userEvent.click(await screen.findByRole('button', { name: 'End of night…' }));
  await userEvent.click(screen.getByRole('button', { name: 'End of night' }));
  expect(await screen.findByText('End of night complete')).toBeTruthy();
  for (const panel of ['Report summary', 'Settlement closeout', 'Private archive']) expect(await screen.findByText(panel)).toBeTruthy();
  await waitFor(() => expect(server.sent(close)).toHaveLength(1));
});
