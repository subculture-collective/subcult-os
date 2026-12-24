// @vitest-environment jsdom
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it } from 'vitest';
import { heldReply, refuse, renderAt } from '../test/dom';
import { reminder } from '../test/eventEditorApi';
import { workspaceApi } from '../test/workspaceApi';
import { WorkspaceView } from '../views/WorkspaceView';

// These run the panel on the workspace page, which shows its errors.
const read = 'GET /api/workspaces/workspace-1/reminders';
const sweep = 'POST /api/workspaces/workspace-1/reminders/sweep';

function open(replies: Record<string, unknown> = {}) {
  const server = workspaceApi('owner', replies);
  renderAt('/workspace?workspaceId=workspace-1', <WorkspaceView />);
  return server;
}

it('says it is loading, then shows the reminders', async () => {
  const reply = heldReply();
  open({ [read]: reply.reply });
  expect(await screen.findByText('Loading reminder activity…')).toBeTruthy();
  reply.send([reminder]);
  expect(await screen.findByText(reminder.subject)).toBeTruthy();
  expect(screen.getByRole('heading', { name: '1 reminder' })).toBeTruthy();
});

it('shows what a sweep added', async () => {
  const server = open({ [read]: [] });
  server.routes[sweep] = () => {
    server.routes[read] = [reminder];
    return {};
  };
  expect(await screen.findByText('No reminder activity yet.')).toBeTruthy();
  await userEvent.click(screen.getByRole('button', { name: 'Run reminder sweep' }));
  expect(await screen.findByText(reminder.subject)).toBeTruthy();
  expect(server.sent(sweep)).toHaveLength(1);
});

it('keeps the log when a sweep fails', async () => {
  open({ [sweep]: refuse(500, 'could not sweep reminders') });
  await screen.findByText(reminder.subject);
  await userEvent.click(screen.getByRole('button', { name: 'Run reminder sweep' }));
  expect((await screen.findByRole('alert')).textContent).toContain('could not sweep reminders');
  expect(screen.getByText(reminder.subject)).toBeTruthy();
});

it('drops the log when a sweep shows that access was lost', async () => {
  const server = open({ [sweep]: refuse(403, 'forbidden') });
  await screen.findByText(reminder.subject);
  server.routes[read] = refuse(403, 'forbidden');
  await userEvent.click(screen.getByRole('button', { name: 'Run reminder sweep' }));
  await waitFor(() => expect(screen.queryByText('Reminder activity')).toBeNull());
  expect(screen.getByRole('alert').textContent).toContain('You do not have access to this.');
});

it('stays when the contacts around it cannot load', async () => {
  open({ 'GET /api/workspaces/workspace-1/contacts': refuse(503, 'contacts are down') });
  expect(await screen.findByText(reminder.subject)).toBeTruthy();
});
