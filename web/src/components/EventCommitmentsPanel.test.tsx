// @vitest-environment jsdom
import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it } from 'vitest';
import { heldReply, refuse, renderAt } from '../test/dom';
import { commitment, eventEditorApi, publishedEvent } from '../test/eventEditorApi';
import { EventEditorView } from '../views/EventEditorView';

// These run the panel on the event page, which shows its messages.
const read = 'GET /api/events/event-1/commitments';
const create = 'POST /api/workspaces/workspace-1/commitments';
const update = 'PATCH /api/workspaces/workspace-1/commitments/commitment-1';

function open(replies: Record<string, unknown> = {}) {
  const server = eventEditorApi({ ...publishedEvent, timeZone: 'Asia/Tokyo' }, 'owner', replies);
  renderAt('/events/event-1', <EventEditorView eventId="event-1" />);
  return server;
}

async function openList(replies: Record<string, unknown> = {}) {
  const server = open(replies);
  const list = (await screen.findByText('Confirm projector')).closest('section')!;
  return { server, list };
}

it('says it is loading, then shows the commitments', async () => {
  const reply = heldReply();
  open({ [read]: reply.reply });
  expect(await screen.findByText('Loading commitments…')).toBeTruthy();
  reply.send([commitment]);
  expect(await screen.findByText('Confirm projector')).toBeTruthy();
});

it('adds a commitment and clears the form', async () => {
  const { server, list } = await openList({ [create]: { ...commitment, id: 'commitment-2', title: 'Hire a van' } });
  expect(within(list).getByText(/Due Jun 15, 2026, 3:00 AM GMT\+9/)).toBeTruthy();
  await userEvent.type(within(list).getByLabelText('Title'), 'Hire a van');
  fireEvent.change(within(list).getByLabelText('Due at'), { target: { value: '2026-06-13T18:00' } });
  await userEvent.click(within(list).getByRole('button', { name: 'Add commitment' }));
  expect(await within(list).findByText('Hire a van')).toBeTruthy();
  expect(within(list).getByLabelText('Title')).toHaveProperty('value', '');
  expect(server.sent(create)).toEqual([expect.objectContaining({ title: 'Hire a van', eventId: 'event-1', dueAt: '2026-06-13T09:00:00.000Z' })]);
});

it('changes a status, and leaves it alone when that fails', async () => {
  const { server, list } = await openList({ [update]: refuse(500, 'could not update commitment') });
  const status = () => within(list).getByText('Confirm projector').closest('article')!.querySelector('span')!.textContent;
  const before = status();
  await userEvent.click(within(list).getByRole('button', { name: 'Mark done' }));
  expect(await screen.findByText('could not update commitment')).toBeTruthy();
  expect(status()).toBe(before);

  server.routes[update] = { ...commitment, status: 'done' };
  await userEvent.click(within(list).getByRole('button', { name: 'Mark done' }));
  await waitFor(() => expect(status()).toMatch(/done/i));
  expect(server.sent(update)).toEqual([{ status: 'done' }, { status: 'done' }]);
});

it('drops the list when a change shows that access was lost', async () => {
  const { server, list } = await openList({ [update]: refuse(403, 'forbidden') });
  server.routes[read] = refuse(403, 'forbidden');
  await userEvent.click(within(list).getByRole('button', { name: 'Mark done' }));
  await waitFor(() => expect(screen.queryByText('Event commitments')).toBeNull());
  expect(screen.getByText('You do not have access to this.')).toBeTruthy();
});

it('says nothing about commitments the viewer may not read', async () => {
  open({ [read]: refuse(403, 'forbidden') });
  await screen.findByText('Staffing board');
  await waitFor(() => expect(screen.queryByText('Event commitments')).toBeNull());
  expect(screen.queryByText('You do not have access to this.')).toBeNull();
});
