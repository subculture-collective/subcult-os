// @vitest-environment jsdom
import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it } from 'vitest';
import type { WorkspaceRole } from '../domain';
import { heldReply, refuse, renderAt } from '../test/dom';
import { formatShowTime, viewerTimeZone } from '../modules/showTime/showTime';
import { closedEvent, commitment } from '../test/eventEditorApi';
import { workspaceApi } from '../test/workspaceApi';
import { WorkspaceView } from '../views/WorkspaceView';

// These run the panel on the workspace page, which shows its errors.
const read = 'GET /api/workspaces/workspace-1/commitments';
const create = 'POST /api/workspaces/workspace-1/commitments';
const update = 'PATCH /api/workspaces/workspace-1/commitments/commitment-1';

function open(replies: Record<string, unknown> = {}, viewer: WorkspaceRole = 'owner') {
  const server = workspaceApi(viewer, replies);
  renderAt('/workspace?workspaceId=workspace-1', <WorkspaceView />);
  return server;
}

async function openList(replies: Record<string, unknown> = {}, viewer?: WorkspaceRole) {
  const server = open(replies, viewer);
  const list = (await screen.findByText(commitment.title)).closest('section')!;
  return { server, list: within(list) };
}

it('holds its place while it loads, then shows the commitments', async () => {
  const reply = heldReply();
  open({ [read]: reply.reply });
  const panel = (await screen.findByText('Commitments')).closest('section')!;
  expect(panel.textContent).toContain('Loading…');
  reply.send([commitment]);
  expect((await screen.findByText(commitment.title)).closest('article')!.textContent).toContain('Night Market');
});

it('adds a commitment to an event and clears the form', async () => {
  const { server, list } = await openList({ [create]: { ...commitment, id: 'commitment-2', title: 'Hire a van' } });
  await userEvent.type(list.getByLabelText('Title'), 'Hire a van');
  await userEvent.selectOptions(list.getByLabelText('Event'), 'Night Market');
  await userEvent.click(list.getByRole('button', { name: 'Add commitment' }));
  expect(await list.findByText('Hire a van')).toBeTruthy();
  expect(list.getByLabelText('Title')).toHaveProperty('value', '');
  expect(server.sent(create)).toEqual([expect.objectContaining({ title: 'Hire a van', eventId: 'event-1' })]);
});

it("reads and shows a due date in the event's time zone, or in the reader's without an event", async () => {
  const event = { ...closedEvent, timeZone: 'Asia/Tokyo' };
  const loose = { ...commitment, id: 'commitment-2', title: 'Pay the rent', eventId: undefined };
  const { server, list } = await openList({ 'GET /api/workspaces/workspace-1/events': [event], [read]: [commitment, loose], [create]: { ...commitment, id: 'commitment-3', title: 'Hire a van' } });
  expect(await list.findByText(/Due Jun 15, 2026, 3:00 AM GMT\+9 · Night Market/)).toBeTruthy();
  expect(list.getByText('Pay the rent').closest('article')!.textContent).toContain(`Due ${formatShowTime(loose.dueAt!, viewerTimeZone())} · Workspace level`);
  expect(list.getByText(/^Times are in this browser's time zone, /)).toBeTruthy();
  await userEvent.type(list.getByLabelText('Title'), 'Hire a van');
  fireEvent.change(list.getByLabelText('Due at'), { target: { value: '2026-06-13T18:00' } });
  await userEvent.selectOptions(list.getByLabelText('Event'), 'Night Market');
  expect(list.getByText("Times are in the show's time zone, Asia/Tokyo.")).toBeTruthy();
  await userEvent.click(list.getByRole('button', { name: 'Add commitment' }));
  await waitFor(() => expect(server.sent(create)).toEqual([expect.objectContaining({ dueAt: '2026-06-13T09:00:00.000Z', eventId: 'event-1' })]));
});

it('changes a status, and leaves it alone when that fails', async () => {
  const { server, list } = await openList({ [update]: refuse(500, 'could not update commitment') });
  const status = () => list.getByText(commitment.title).closest('article')!.querySelector('span')!.textContent;
  await userEvent.click(list.getByRole('button', { name: 'Mark done' }));
  expect((await screen.findByRole('alert')).textContent).toContain('could not update commitment');
  expect(status()).toBe('Open');

  server.routes[update] = { ...commitment, status: 'done' };
  await userEvent.click(list.getByRole('button', { name: 'Mark done' }));
  await waitFor(() => expect(status()).toBe('Done'));
  expect(screen.queryByRole('alert')).toBeNull();
});

it('drops the list when a change shows that access was lost', async () => {
  const { server, list } = await openList({ [update]: refuse(403, 'forbidden') });
  server.routes[read] = refuse(403, 'forbidden');
  await userEvent.click(list.getByRole('button', { name: 'Mark done' }));
  await waitFor(() => expect(screen.queryByText('Commitments')).toBeNull());
  expect(screen.getByRole('alert').textContent).toContain('You do not have access to this.');
});

it('shows crew the commitments they own without controls', async () => {
  const { list } = await openList({ [read]: [commitment] }, 'crew');
  expect(list.queryAllByRole('button')).toHaveLength(0);
});
