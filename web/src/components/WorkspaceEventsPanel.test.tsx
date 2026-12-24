// @vitest-environment jsdom
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it } from 'vitest';
import type { WorkspaceRole } from '../domain';
import { heldReply, pageText, refuse, renderAt } from '../test/dom';
import { closedEvent, publishedEvent } from '../test/eventEditorApi';
import { archiveSummary, workspaceApi } from '../test/workspaceApi';
import { WorkspaceView } from '../views/WorkspaceView';

// These run the panel on the workspace page, which shows its messages.
const events = 'GET /api/workspaces/workspace-1/events';
const archives = 'GET /api/workspaces/workspace-1/archives';
const doors = `${archives}?q=doors`;
const seed = 'POST /api/events/event-1/archive/seed-draft';
const seeded = { ...closedEvent, id: 'event-2', title: 'Night Market II', status: 'draft' };

function open(replies: Record<string, unknown> = {}, { viewer = 'owner' as WorkspaceRole, search = '' } = {}) {
  const server = workspaceApi(viewer, replies);
  renderAt(`/workspace?workspaceId=workspace-1${search}`, <WorkspaceView />);
  return server;
}

async function openArchive(replies: Record<string, unknown> = {}, options = {}) {
  const server = open(replies, options);
  await screen.findByLabelText('Search archives');
  return server;
}

it('shows the events while the archive loads, without offering a draft that may exist', async () => {
  const reply = heldReply();
  open({ [archives]: reply.reply });
  const panel = (await screen.findByText('Workspace archive')).closest('section')!;
  expect(panel.textContent).toContain('Loading…');
  expect(screen.getByRole('heading', { name: 'Night Market' })).toBeTruthy();
  expect(screen.queryByRole('button', { name: 'Seed next draft' })).toBeNull();
  reply.send([archiveSummary]);
  expect(await screen.findAllByRole('button', { name: 'Seed next draft' })).toHaveLength(2);
});

it('lists past events and offers the next draft', async () => {
  await openArchive({ [events]: [{ ...closedEvent, staffingOpenCount: 1 }] });
  for (const shown of ['Use lessons to seed the next draft.', '1 note', 'No seeded draft yet', 'Unresolved staffing remains before closeout.']) expect(pageText()).toContain(shown);
  expect(screen.getAllByRole('link', { name: 'Open archive' })).toHaveLength(2);
});

it('links a seeded draft instead of offering another', async () => {
  await openArchive({ [events]: [{ ...closedEvent, staffingCompletedCount: 1 }], [archives]: [{ ...archiveSummary, seededEventId: 'event-2' }] });
  const links = screen.getAllByRole('link', { name: 'Open seeded draft' });
  expect(links.map((link) => link.getAttribute('href'))).toEqual(['/events/event-2', '/events/event-2']);
  expect(screen.queryByRole('button', { name: 'Seed next draft' })).toBeNull();
  expect(pageText()).toContain('All staffing complete.');
});

it('seeds a draft, and shows it with the events and in the archive', async () => {
  const server = await openArchive({ [seed]: seeded });
  await userEvent.click(screen.getAllByRole('button', { name: 'Seed next draft' })[0]);
  expect(await screen.findByText('Seeded next draft: Night Market II')).toBeTruthy();
  expect(screen.getByRole('heading', { name: 'Night Market II' })).toBeTruthy();
  expect(screen.getAllByRole('link', { name: 'Open seeded draft' })).toHaveLength(2);
  expect(server.sent(seed)).toHaveLength(1);
});

it('still offers the draft when seeding fails', async () => {
  await openArchive({ [seed]: refuse(500, 'could not seed draft') });
  await userEvent.click(screen.getAllByRole('button', { name: 'Seed next draft' })[1]);
  expect((await screen.findByRole('alert')).textContent).toContain('could not seed draft');
  await waitFor(() => expect(screen.getAllByRole('button', { name: 'Seed next draft' })).toHaveLength(2));
});

it('searches the archive and keeps the search in the address', async () => {
  await openArchive({ [doors]: [{ ...archiveSummary, title: 'Doors Only' }] });
  await userEvent.type(screen.getByLabelText('Search archives'), ' doors {Enter}');
  expect(await screen.findByRole('heading', { name: 'Doors Only' })).toBeTruthy();
  expect(window.location.search).toBe('?workspaceId=workspace-1&q=doors');
});

it('starts from the search in the address and can be reset', async () => {
  await openArchive({ [doors]: [] }, { search: '&q=doors' });
  expect(pageText()).toContain('No archives matched your search');
  expect(pageText()).toContain('Try a different search or reset the filter to show every private archive.');
  await userEvent.click(screen.getByRole('button', { name: 'Reset' }));
  await waitFor(() => expect(pageText()).toContain('No seeded draft yet'));
  expect(window.location.search).toBe('?workspaceId=workspace-1');
});

it('keeps the events when the archive cannot load', async () => {
  open({ [archives]: refuse(503, 'archives are down') });
  expect((await screen.findByRole('alert')).textContent).toContain('archives are down');
  expect(screen.queryByText('Workspace archive')).toBeNull();
  expect(screen.getByRole('heading', { name: 'Night Market' })).toBeTruthy();
});

it('drops the archive when a search shows that access was lost', async () => {
  const server = await openArchive({ [doors]: refuse(403, 'forbidden') });
  server.routes[archives] = refuse(403, 'forbidden');
  await userEvent.type(screen.getByLabelText('Search archives'), 'doors{Enter}');
  await waitFor(() => expect(screen.queryByText('Workspace archive')).toBeNull());
  expect(screen.getByRole('alert').textContent).toContain('You do not have access to this.');
  expect(screen.getByRole('heading', { name: 'Night Market' })).toBeTruthy();
});

it('does not ask for the archive on behalf of crew', async () => {
  const server = open({}, { viewer: 'crew' });
  expect(await screen.findByRole('heading', { name: 'Night Market' })).toBeTruthy();
  expect(server.sent(archives)).toHaveLength(0);
});

it.each<[WorkspaceRole, string[]]>([
  ['owner', ['New event', 'View editor', 'Open Door', 'Share public page', 'End night']],
  ['organizer', ['New event', 'View editor', 'Share public page']],
  ['door', ['Open event', 'Open Door', 'Share public page']],
  ['crew', ['Open event', 'Share public page']],
])('offers the %s of a live show what the server lets them do', async (viewer, offered) => {
  open({ [events]: [publishedEvent] }, { viewer });
  const heading = await screen.findByRole('heading', { name: 'Night Market' });
  const panel = heading.closest('article')!.parentElement!.parentElement!;
  expect([...panel.querySelectorAll('a')].map((link) => link.textContent)).toEqual(offered);
});
