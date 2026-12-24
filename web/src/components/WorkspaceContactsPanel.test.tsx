// @vitest-environment jsdom
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it } from 'vitest';
import { heldReply, refuse, renderAt } from '../test/dom';
import { contact, workspaceApi } from '../test/workspaceApi';
import { WorkspaceView } from '../views/WorkspaceView';

// These run the panel on the workspace page, which shows its errors.
const read = 'GET /api/workspaces/workspace-1/contacts';
const create = 'POST /api/workspaces/workspace-1/contacts';
const update = 'PATCH /api/workspaces/workspace-1/contacts/contact-1';

function open(replies: Record<string, unknown> = {}) {
  const server = workspaceApi('owner', replies);
  renderAt('/workspace?workspaceId=workspace-1', <WorkspaceView />);
  return server;
}

async function openList(replies: Record<string, unknown> = {}) {
  const server = open(replies);
  const list = (await screen.findByText('Mira Door')).closest('section')!;
  return { server, list: within(list) };
}

it('holds its place while it loads, then shows the contacts', async () => {
  const reply = heldReply();
  open({ [read]: reply.reply });
  const panel = (await screen.findByText('Contacts')).closest('section')!;
  expect(panel.textContent).toContain('Loading…');
  reply.send([contact]);
  expect(await screen.findByText('Mira Door')).toBeTruthy();
});

it('adds a contact and clears the form', async () => {
  const { server, list } = await openList({ [create]: { ...contact, id: 'contact-2', displayName: 'Ada Rigger' } });
  await userEvent.type(list.getByLabelText('Display name'), ' Ada Rigger ');
  await userEvent.type(list.getByLabelText('Tags'), 'crew, Crew');
  await userEvent.click(list.getByRole('button', { name: 'Add contact' }));
  expect(await list.findByText('Ada Rigger')).toBeTruthy();
  expect(list.getByLabelText('Display name')).toHaveProperty('value', '');
  expect(server.sent(create)).toEqual([{ displayName: 'Ada Rigger', notes: '', tags: ['crew'] }]);
});

it('clears an email that was emptied, and keeps the edit open when saving fails', async () => {
  const { server, list } = await openList({ [update]: refuse(500, 'could not save contact') });
  await userEvent.click(list.getByRole('button', { name: 'Edit' }));
  await userEvent.clear(list.getByLabelText('Email'));
  await userEvent.click(list.getByRole('button', { name: 'Save contact' }));
  expect((await screen.findByRole('alert')).textContent).toContain('could not save contact');
  expect(list.getByLabelText('Display name')).toHaveProperty('value', 'Mira Door');

  server.routes[update] = { ...contact, email: null };
  await userEvent.click(list.getByRole('button', { name: 'Save contact' }));
  expect(await list.findByRole('button', { name: 'Add contact' })).toBeTruthy();
  expect(screen.queryByRole('alert')).toBeNull();
  expect(server.sent(update)[1]).toMatchObject({ phone: contact.phone, clearEmail: true, clearPhone: false });
});

it('drops the contacts when a change shows that access was lost', async () => {
  const { server, list } = await openList({ [update]: refuse(403, 'forbidden') });
  server.routes[read] = refuse(403, 'forbidden');
  await userEvent.click(list.getByRole('button', { name: 'Edit' }));
  await userEvent.click(list.getByRole('button', { name: 'Save contact' }));
  await waitFor(() => expect(screen.queryByText('Mira Door')).toBeNull());
  expect(screen.getByRole('alert').textContent).toContain('You do not have access to this.');
});
