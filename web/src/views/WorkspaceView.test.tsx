// @vitest-environment jsdom
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import type { WorkspaceRole } from '../domain';
import { pageText, refuse, renderAt } from '../test/dom';
import { closedEvent, commitment, reminder, template } from '../test/eventEditorApi';
import { archiveSummary, workspaceApi } from '../test/workspaceApi';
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
    for (const shown of ['Operator home', 'Contacts', 'Mira Door', 'trusted', 'Private note:', 'Commitments', commitment.title, 'Event templates', template.privateNotes, 'Reminder activity', reminder.preview]) {
      expect(pageText()).toContain(shown);
    }
    for (const control of ownerControls) expect(screen.getAllByRole('button', { name: control })).not.toHaveLength(0);
  });

  it('shows an organizer the same panels without controls', async () => {
    await open('organizer');
    await screen.findByText(reminder.subject);
    await screen.findByText(template.name);
    await screen.findByText('Mira Door');
    await screen.findByText(commitment.title);
    for (const shown of ['Mira Door', commitment.title, 'Workspace archive', 'Invitations']) expect(pageText()).toContain(shown);
    for (const control of [...ownerControls, 'Create invite']) expect(screen.queryByRole('button', { name: control })).toBeNull();
  });

  it('shows crew the events they work without member, invitation or archive panels', async () => {
    const server = await open('crew');
    expect(await screen.findByText('No commitments yet.')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Add commitment' })).toBeNull();
    for (const refused of ['contacts', 'event-templates', 'reminders']) expect(server.sent(`GET /api/workspaces/workspace-1/${refused}`)).toHaveLength(0);
    expect(pageText()).toContain('Operator home');
    expect(pageText()).toContain('Night Market');
    for (const coordinatorOnly of ['Workspace archive', 'Invitations', 'Manage member roles', 'Invite member', 'Contacts', 'Event templates', 'Reminder activity']) {
      expect(pageText()).not.toContain(coordinatorOnly);
    }
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('shows a participant only their landing page, without operator data or controls', async () => {
    const server = await open('participant');
    expect(screen.getByRole('link', { name: 'Open my shifts' }).getAttribute('href')).toBe('/participant');
    expect(pageText()).toContain('Back Room');
    for (const operatorOnly of ['Operator home', 'Add contact', 'Add commitment', 'Invite member', 'Manage member roles', 'Add template']) {
      expect(pageText()).not.toContain(operatorOnly);
    }
    expect(server.sent('GET /api/workspaces/workspace-1/events')).toHaveLength(0);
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

describe('workspace archive', () => {
  it('lists past events and offers the next draft', async () => {
    await open('owner', { 'GET /api/workspaces/workspace-1/events': [{ ...closedEvent, staffingOpenCount: 1 }] });
    for (const shown of ['Use lessons to seed the next draft.', '1 note', 'No seeded draft yet', 'Unresolved staffing remains before closeout.']) expect(pageText()).toContain(shown);
    expect(screen.getByPlaceholderText('Search titles, locations, or notes')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Reset' })).toBeTruthy();
    expect(screen.getAllByRole('link', { name: 'Open archive' })).not.toHaveLength(0);
  });

  it('links a seeded draft instead of offering another', async () => {
    await open('owner', {
      'GET /api/workspaces/workspace-1/events': [{ ...closedEvent, staffingCompletedCount: 1 }],
      'GET /api/workspaces/workspace-1/archives': [{ ...archiveSummary, seededEventId: 'event-2' }],
    });
    for (const link of screen.getAllByRole('link', { name: 'Open seeded draft' })) expect(link.getAttribute('href')).toBe('/events/event-2');
    expect(screen.queryByRole('button', { name: 'Seed next draft' })).toBeNull();
    expect(pageText()).toContain('All staffing complete.');
  });

  it('seeds a draft and shows it with the events', async () => {
    const seeded = { ...closedEvent, id: 'event-2', title: 'Night Market II', status: 'draft' };
    const server = await open('owner', { 'POST /api/events/event-1/archive/seed-draft': seeded });
    await userEvent.click(screen.getAllByRole('button', { name: 'Seed next draft' })[0]);
    expect(await screen.findByText('Seeded next draft: Night Market II')).toBeTruthy();
    expect(screen.getByRole('heading', { name: 'Night Market II' })).toBeTruthy();
    expect(screen.getAllByRole('link', { name: 'Open seeded draft' })).not.toHaveLength(0);
    expect(server.sent('POST /api/events/event-1/archive/seed-draft')).toHaveLength(1);
  });

  it('starts from the search in the address and can be reset', async () => {
    await open('owner', { 'GET /api/workspaces/workspace-1/archives?q=doors': [] }, '/workspace?workspaceId=workspace-1&q=doors');
    expect(pageText()).toContain('No archives matched your search');
    expect(pageText()).toContain('Try a different search or reset the filter to show every private archive.');
    await userEvent.click(screen.getByRole('button', { name: 'Reset' }));
    await waitFor(() => expect(pageText()).toContain('No seeded draft yet'));
    expect(window.location.search).toBe('?workspaceId=workspace-1');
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

  it('creates a first workspace', async () => {
    const server = workspaceApi('owner', {
      'GET /api/me': { id: 'person-1', email: 'viewer@example.com', displayName: null, workspaces: [] },
      'POST /api/workspaces': { id: 'workspace-3', name: 'New Room', role: 'owner' },
      'GET /api/workspaces/workspace-3/reminders': [],
      'GET /api/workspaces/workspace-3/event-templates': [],
      'GET /api/workspaces/workspace-3/contacts': [],
      'GET /api/workspaces/workspace-3/commitments': [],
    });
    renderAt('/workspace', <WorkspaceView />);
    await userEvent.type(await screen.findByLabelText('Workspace name'), ' New Room ');
    await userEvent.click(screen.getByRole('button', { name: 'Create workspace' }));
    expect(await screen.findByRole('heading', { name: 'New Room' })).toBeTruthy();
    expect(server.sent('POST /api/workspaces')).toEqual([{ name: 'New Room' }]);
    expect(window.location.search).toBe('?workspaceId=workspace-3');
  });
});
