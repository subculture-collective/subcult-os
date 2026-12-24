// @vitest-environment jsdom
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it } from 'vitest';
import { heldReply, refuse, renderAt } from '../test/dom';
import { template } from '../test/eventEditorApi';
import { workspaceApi } from '../test/workspaceApi';
import { WorkspaceView } from '../views/WorkspaceView';

// These run the panel on the workspace page, which shows its errors.
const read = 'GET /api/workspaces/workspace-1/event-templates';
const create = 'POST /api/workspaces/workspace-1/event-templates';
const update = 'PATCH /api/workspaces/workspace-1/event-templates/template-1';
const remove = 'DELETE /api/workspaces/workspace-1/event-templates/template-1';

function open(replies: Record<string, unknown> = {}) {
  const server = workspaceApi('owner', replies);
  renderAt('/workspace?workspaceId=workspace-1', <WorkspaceView />);
  return server;
}

async function openList(replies: Record<string, unknown> = {}) {
  const server = open(replies);
  const list = (await screen.findByText(template.name)).closest('section')!;
  return { server, list: within(list) };
}

it('holds its place while it loads, then shows the templates', async () => {
  const reply = heldReply();
  open({ [read]: reply.reply });
  const panel = (await screen.findByText('Event templates')).closest('section')!;
  expect(panel.textContent).toContain('Loading…');
  reply.send([template]);
  expect(await screen.findByText(template.name)).toBeTruthy();
});

it('adds a priced template and says so', async () => {
  const { server, list } = await openList({ [create]: { ...template, id: 'template-2', name: 'Basement Show' } });
  await userEvent.type(list.getByLabelText('Name'), 'Basement Show');
  await userEvent.type(list.getByLabelText('Title'), 'Loud Night');
  await userEvent.type(list.getByLabelText('Ticket allocation'), '80');
  await userEvent.click(list.getByRole('radio', { name: /Fixed paid ticket/ }));
  await userEvent.clear(list.getByLabelText(/^Price in USD/));
  await userEvent.type(list.getByLabelText(/^Price in USD/), '12.50');
  await userEvent.click(list.getByRole('button', { name: 'Add template' }));
  expect(await list.findByText('Created Basement Show.')).toBeTruthy();
  expect(list.getByText('Basement Show')).toBeTruthy();
  expect(list.getByLabelText('Name')).toHaveProperty('value', '');
  expect(server.sent(create)).toEqual([expect.objectContaining({ title: 'Loud Night', ticketAllocation: 80, pricingMode: 'fixed', ticketPriceCents: 1250 })]);
});

it('keeps the edit open when saving fails, then saves it', async () => {
  const { server, list } = await openList({ [update]: refuse(500, 'could not save template') });
  await userEvent.click(list.getByRole('button', { name: 'Edit' }));
  await userEvent.click(list.getByRole('button', { name: 'Save template' }));
  expect((await screen.findByRole('alert')).textContent).toContain('could not save template');
  expect(list.getByLabelText('Name')).toHaveProperty('value', template.name);

  server.routes[update] = template;
  await userEvent.click(list.getByRole('button', { name: 'Save template' }));
  expect(await list.findByText(`Updated ${template.name}.`)).toBeTruthy();
  expect(screen.queryByRole('alert')).toBeNull();
});

it('closes the edit of a template that is deleted', async () => {
  const { list } = await openList({ [remove]: {} });
  await userEvent.click(list.getByRole('button', { name: 'Edit' }));
  await userEvent.click(list.getByRole('button', { name: 'Delete' }));
  expect(await list.findByText('Template deleted.')).toBeTruthy();
  expect(list.queryByText(template.name)).toBeNull();
  expect(list.getByRole('button', { name: 'Add template' })).toBeTruthy();
});

it('drops the templates when a change shows that access was lost', async () => {
  const { server, list } = await openList({ [remove]: refuse(403, 'forbidden') });
  server.routes[read] = refuse(403, 'forbidden');
  await userEvent.click(list.getByRole('button', { name: 'Delete' }));
  await waitFor(() => expect(screen.queryByText('Event templates')).toBeNull());
  expect(screen.getByRole('alert').textContent).toContain('You do not have access to this.');
});
