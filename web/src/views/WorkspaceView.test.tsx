// @vitest-environment jsdom
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import type { WorkspaceRole } from '../domain';
import { pageText, refuse, renderAt } from '../test/dom';
import { commitment, reminder, template, workspace } from '../test/eventEditorApi';
import { user, workspaceApi } from '../test/workspaceApi';
import { WorkspaceView } from './WorkspaceView';

const ownerControls = ['Run reminder sweep', 'Add contact', 'Add commitment', 'Mark done', 'Add template', 'Edit', 'Delete', 'Seed next draft'];

async function open(viewer: WorkspaceRole, replies: Record<string, unknown> = {}, url = '/workspace?workspaceId=workspace-1') {
  const server = workspaceApi(viewer, replies);
  renderAt(url, <WorkspaceView />);
  await screen.findByRole('heading', { name: 'Main Room' });
  return server;
}

describe('workspace', () => {
  it('shows an owner every panel with its controls', async () => {
    await open('owner');
    await screen.findByText(reminder.subject);
    await screen.findByText(template.name);
    await screen.findByText('Mira Door');
    await screen.findByText(commitment.title);
    await screen.findByText('Workspace archive');
    for (const shown of ['Operator home', 'Contacts', 'Mira Door', 'trusted', 'Private note:', 'Commitments', commitment.title, 'Event templates', template.privateNotes, 'Reminder activity', reminder.preview]) {
      expect(pageText()).toContain(shown);
    }
    for (const control of ownerControls) expect(screen.getAllByRole('button', { name: control })).not.toHaveLength(0);
  });

  it('does not offer to sign in to someone who is signed in', async () => {
    await open('owner');
    expect(screen.queryByRole('link', { name: 'Sign in' })).toBeNull();
  });

  it('offers to sign in when the session has ended', async () => {
    workspaceApi('owner', { 'GET /api/me': refuse(401, 'unauthorized') });
    renderAt('/workspace', <WorkspaceView />);
    expect((await screen.findByRole('link', { name: 'Sign in' })).getAttribute('href')).toBe('/login');
  });

  it('leads back here when the session ends while the page is open', async () => {
    const server = await open('owner');
    server.routes['POST /api/workspaces/workspace-1/reminders/sweep'] = refuse(401, 'unauthorized');
    await userEvent.click(await screen.findByRole('button', { name: 'Run reminder sweep' }));
    expect((await screen.findByRole('link', { name: 'Sign in' })).getAttribute('href')).toBe(`/login?next=${encodeURIComponent('/workspace?workspaceId=workspace-1')}`);
    expect(screen.getAllByRole('alert')).toHaveLength(1);
  });

  it('shows an organizer the same panels without controls', async () => {
    await open('organizer');
    await screen.findByText(reminder.subject);
    await screen.findByText(template.name);
    await screen.findByText('Mira Door');
    await screen.findByText(commitment.title);
    await screen.findByText('Workspace archive');
    for (const shown of ['Mira Door', commitment.title, 'Workspace archive', 'Invitations']) expect(pageText()).toContain(shown);
    expect(screen.getByRole('link', { name: 'Announcements' }).getAttribute('href')).toBe('/workspace/workspace-1/announcements');
    expect(screen.queryByRole('link', { name: 'Manage members' })).toBeNull();
    for (const control of [...ownerControls, 'Create invite']) expect(screen.queryByRole('button', { name: control })).toBeNull();
  });

  it('shows crew the events they work without member, invitation or archive panels', async () => {
    const server = await open('crew');
    expect(await screen.findByText('You have no commitments here.')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Add commitment' })).toBeNull();
    for (const refused of ['contacts', 'event-templates', 'reminders']) expect(server.sent(`GET /api/workspaces/workspace-1/${refused}`)).toHaveLength(0);
    expect(pageText()).toContain('Operator home');
    expect(pageText()).toContain('Night Market');
    for (const coordinatorOnly of ['Workspace archive', 'Invitations', 'Manage members', 'Invite member', 'Contacts', 'Event templates', 'Reminder activity', 'Announcements']) {
      expect(pageText()).not.toContain(coordinatorOnly);
    }
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('shows a participant only their landing page, without operator data or controls', async () => {
    const server = await open('participant');
    expect(screen.getByRole('link', { name: 'Open my shifts' }).getAttribute('href')).toBe('/participant');
    expect(pageText()).toContain('Back Room');
    for (const operatorOnly of ['Operator home', 'Add contact', 'Add commitment', 'Invite member', 'Manage members', 'Add template']) {
      expect(pageText()).not.toContain(operatorOnly);
    }
    expect(server.sent('GET /api/workspaces/workspace-1/events')).toHaveLength(0);
  });

  it.each(['owner', 'crew', 'participant'] as const)('tells %s why the workspace is blocked', async (viewer) => {
    await open(viewer, { 'GET /api/workspaces/workspace-1': { ...workspace(viewer), blockedReason: 'Reported by three guests.' } });
    const notice = screen.getByRole('region', { name: 'Blocked workspace' });
    expect(notice.textContent).toContain('Reason: Reported by three guests.');
    expect(notice.textContent).toContain('refunds and cancelling a show still work');
  });

  it('stays usable when private panels are refused', async () => {
    await open('owner', {
      'GET /api/workspaces/workspace-1/contacts': refuse(403, 'forbidden'),
      'GET /api/workspaces/workspace-1/commitments': refuse(403, 'forbidden'),
    });
    expect(pageText()).toContain('Night Market');
    await waitFor(() => expect(screen.queryByText('Contacts')).toBeNull());
    await waitFor(() => expect(screen.queryByText('Commitments')).toBeNull());
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('keeps the rest of the page when one panel cannot load', async () => {
    await open('owner', { 'GET /api/workspaces/workspace-1/contacts': refuse(503, 'contacts are down') });
    expect((await screen.findByRole('alert')).textContent).toContain('contacts are down');
    expect(screen.queryByText('Contacts')).toBeNull();
    expect(await screen.findByText(commitment.title)).toBeTruthy();
    expect(pageText()).toContain('Night Market');
  });
});

describe('workspace selection', () => {
  it('shows no staffing copy for an event without staffing items', async () => {
    await open('owner');
    expect(pageText()).toContain('No staffing items yet.');
  });

  it('shows another workspace when the requested one is not available', async () => {
    await open('owner', { 'GET /api/workspaces/workspace-9': refuse(403, 'forbidden') }, '/workspace?workspaceId=workspace-9');
    expect(pageText()).toContain('That Workspace is not available. Showing an accessible Workspace instead.');
  });

  it('marks the workspace on screen in the switcher', async () => {
    await open('owner');
    expect(screen.getByRole('link', { name: /Main Room/ }).getAttribute('aria-current')).toBe('page');
    const other = screen.getByRole('link', { name: /Back Room/ });
    expect(other.getAttribute('href')).toBe('/workspace?workspaceId=workspace-2');
    expect(other.hasAttribute('aria-current')).toBe(false);
  });

  it('shows no workspace when its events cannot load', async () => {
    workspaceApi('owner', { 'GET /api/workspaces/workspace-1/events': refuse(503, 'events are down') });
    renderAt('/workspace?workspaceId=workspace-1', <WorkspaceView />);
    expect((await screen.findByRole('alert')).textContent).toContain('events are down');
    expect(screen.getByRole('button', { name: 'Retry workspace' })).toBeTruthy();
    expect(pageText()).not.toContain('No events yet');
  });

  it.each([
    ['somebody without one', { ...user('owner'), workspaces: [] }],
    ['crew of another', user('crew')],
    ['a participant of another', user('participant')],
  ])('creates a workspace for %s', async (_, viewer) => {
    const created = { id: 'workspace-3', name: 'New Room', role: 'owner' };
    const server = workspaceApi(viewer.workspaces[0]?.role ?? 'owner', {
      'GET /api/me': viewer,
      'POST /api/workspaces': () => {
        server.routes['GET /api/me'] = { ...viewer, workspaces: [...viewer.workspaces, created] };
        return created;
      },
      'GET /api/workspaces/workspace-3': { ...workspace('owner'), ...created },
      'GET /api/workspaces/workspace-3/events': [],
      'GET /api/workspaces/workspace-3/reminders': [],
      'GET /api/workspaces/workspace-3/archives': [],
      'GET /api/workspaces/workspace-3/event-templates': [],
      'GET /api/workspaces/workspace-3/contacts': [],
      'GET /api/workspaces/workspace-3/commitments': [],
    });
    renderAt('/workspace', <WorkspaceView />);
    const name = await screen.findByLabelText('Workspace name');
    if (viewer.workspaces.length > 0) await userEvent.click(screen.getByText('New workspace'));
    await userEvent.type(name, ' New Room ');
    await userEvent.click(screen.getByRole('button', { name: 'Create workspace' }));
    expect(await screen.findByRole('heading', { name: 'New Room' })).toBeTruthy();
    expect(server.sent('POST /api/workspaces')).toEqual([{ name: 'New Room' }]);
    expect(window.location.search).toBe('?workspaceId=workspace-3');
    // The person who made it is its first member.
    expect(pageText()).toContain(workspace('owner').members[0]!.email);
    expect(screen.getByText('Created New Room. You can invite members or start the first event now.').getAttribute('role')).toBe('status');
    await waitFor(() => expect(document.title).toBe('New Room | Subcult OS'));
  });
});

describe('invitations', () => {
  const invitation = { id: 'invitation-1', workspaceName: 'Main Room', role: 'participant', invitedBy: 'Robin' };
  const invited = { ...user('participant'), workspaces: [], invitations: [invitation] };

  it('lets someone without a workspace join the one they are invited to', async () => {
    const server = workspaceApi('participant', {
      'GET /api/me': invited,
      'POST /api/me/invitations/invitation-1/accept': () => {
        server.routes['GET /api/me'] = user('participant');
        return { id: 'workspace-1', name: 'Main Room', role: 'participant' };
      },
    });
    renderAt('/workspace', <WorkspaceView />);
    expect(await screen.findByRole('heading', { name: 'Join Main Room' })).toBeTruthy();
    expect(pageText()).toContain('Robin invited you.');
    await userEvent.click(screen.getByRole('button', { name: 'Join' }));
    expect(await screen.findByRole('link', { name: 'Open my shifts' })).toBeTruthy();
    expect(pageText()).toContain('You joined Main Room.');
    expect(screen.queryByRole('button', { name: 'Join' })).toBeNull();
    expect(window.location.search).toBe('?workspaceId=workspace-1');
  });

  it('drops an invitation that was declined', async () => {
    const server = workspaceApi('participant', { 'GET /api/me': invited, 'DELETE /api/me/invitations/invitation-1': {} });
    renderAt('/workspace', <WorkspaceView />);
    await userEvent.click(await screen.findByRole('button', { name: 'No thanks' }));
    await waitFor(() => expect(screen.queryByRole('heading', { name: 'Join Main Room' })).toBeNull());
    expect(server.sent('DELETE /api/me/invitations/invitation-1')).toHaveLength(1);
    expect(screen.getByRole('button', { name: 'Create workspace' })).toBeTruthy();
  });

  it('keeps an invitation that could not be accepted', async () => {
    workspaceApi('participant', { 'GET /api/me': invited, 'POST /api/me/invitations/invitation-1/accept': refuse(404, 'This invitation is no longer open.') });
    renderAt('/workspace', <WorkspaceView />);
    await userEvent.click(await screen.findByRole('button', { name: 'Join' }));
    expect((await screen.findByRole('alert')).textContent).toContain('This invitation is no longer open.');
    expect(screen.getByRole('button', { name: 'Join' })).toBeTruthy();
  });

  it('shows the owner the link to pass on, one open invitation for an address, and a way to cancel it', async () => {
    let sent = 0;
    const server = await open('owner', {
      'POST /api/workspaces/workspace-1/invitations': (body: object) => ({ id: `invitation-${++sent}`, workspaceId: 'workspace-1', token: `token-${sent}`, ...body }),
      'DELETE /api/workspaces/workspace-1/invitations/invitation-2': {},
    });
    const form = within(screen.getByRole('button', { name: 'Create invite' }).closest('form')!);
    for (const link of ['/invite/token-1', '/invite/token-2']) {
      await userEvent.type(form.getByLabelText('Email'), 'ada@example.com');
      await userEvent.click(screen.getByRole('button', { name: 'Create invite' }));
      expect(await screen.findByText(`${window.location.origin}${link}`)).toBeTruthy();
    }
    expect(pageText()).not.toContain('/invite/token-1');
    await userEvent.click(screen.getByRole('button', { name: 'Cancel invitation: ada@example.com' }));
    await waitFor(() => expect(pageText()).not.toContain('/invite/token-2'));
    expect(server.sent('DELETE /api/workspaces/workspace-1/invitations/invitation-2')).toHaveLength(1);
  });
});
