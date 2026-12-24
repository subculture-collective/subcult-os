// @vitest-environment jsdom
import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it } from 'vitest';
import type { DevEmailOutboxMessageDTO, EventDTO, WorkspaceRole } from '../domain';
import { heldReply, refuse, renderAt } from '../test/dom';
import { closedEvent, event, publishedEvent } from '../test/eventEditorApi';
import { workspaceApi } from '../test/workspaceApi';
import { buildOperatorGuidance, WorkspaceView } from '../views/WorkspaceView';

// These run the form on the workspace page, with its invitation list and mailbox.
const create = 'POST /api/workspaces/workspace-1/invitations';
const outbox = 'GET /api/dev/email-outbox';
const created = { id: 'invitation-9', workspaceId: 'workspace-1', email: 'new@example.com', role: 'crew', token: 'token-9' };
const email: DevEmailOutboxMessageDTO = {
  id: 'email-1', recipientEmail: 'new@example.com', subject: 'Join Main Room', body: 'Accept at /invite/token-9',
  relatedType: 'invitation', relatedId: 'invitation-9', createdAt: '2026-06-13T20:00:00Z',
};

async function open(viewer: WorkspaceRole, replies: Record<string, unknown> = {}) {
  const server = workspaceApi(viewer, replies);
  renderAt('/workspace?workspaceId=workspace-1', <WorkspaceView />);
  await screen.findByRole('heading', { name: 'Main Room' });
  return server;
}

const form = () => within(document.querySelector<HTMLElement>('#invite-member')!);
const inviteCount = () => screen.getByText('Invites').nextElementSibling!.textContent;

it.each<WorkspaceRole>(['organizer', 'finance', 'door', 'crew', 'participant'])('offers %s neither the form nor a link to it', async (role) => {
  await open(role);
  expect(document.querySelector('#invite-member')).toBeNull();
  expect(buildOperatorGuidance([], 'workspace-1', role).actions.some((action) => action.href === '#invite-member')).toBe(false);
});

const live = { ...publishedEvent, id: 'live' };
it.each<[WorkspaceRole, string[], string[], string[]]>([
  ['owner', ['Create event', 'Import occurrences', 'Lifecycle worklist', 'Invite member'], ['Continue editing', 'Create next event'], ['Open Door', 'Share public page', 'End night']],
  ['organizer', ['Create event', 'Import occurrences', 'Lifecycle worklist'], ['Continue editing', 'Create next event'], ['Open event', 'Share public page']],
  ['finance', ['My assignments'], ['My assignments'], ['Open event', 'Share public page']],
  ['door', ['My assignments'], ['My assignments'], ['Open Door', 'Share public page']],
  ['crew', ['My assignments'], ['My assignments'], ['Open event', 'Share public page']],
])('sends the %s on to what they can do', (role, empty, withDraft, withLive) => {
  const labels = (events: EventDTO[]) => buildOperatorGuidance(events, 'workspace-1', role, Date.parse(live.startsAt)).actions.map((action) => action.label);
  expect(labels([])).toEqual(empty);
  expect(labels([event])).toEqual(withDraft);
  expect(labels([live])).toEqual(withLive);
});

it('follows the clock: the show that is on, then the one to close, then drafts, then the next show', () => {
  const at = (id: string, startsAt: string, from: EventDTO = publishedEvent): EventDTO => ({ ...from, id, title: id, startsAt, endsAt: null });
  const events = [
    at('new-year', '2026-12-31T20:00:00Z'), at('far draft', '2026-12-01T20:00:00Z', event), at('near draft', '2026-07-01T20:00:00Z', event),
    at('friday', '2026-06-19T20:00:00Z'), at('thursday', '2026-06-18T20:00:00Z'), at('may', '2026-05-01T20:00:00Z'),
  ];
  const title = (now: string, role: WorkspaceRole = 'owner', from = events) => buildOperatorGuidance(from, 'workspace-1', role, Date.parse(now)).title;
  expect(title('2026-06-18T23:00:00Z')).toBe('thursday');
  expect(title('2026-06-19T10:00:00Z')).toBe('Close thursday');
  expect(title('2026-06-19T10:00:00Z', 'organizer')).toBe('Finish near draft');
  expect(title('2026-06-19T10:00:00Z', 'door')).toBe('friday');
  expect(title('2026-04-01T10:00:00Z')).toBe('Finish near draft');
  const next = buildOperatorGuidance(events, 'workspace-1', 'crew', Date.parse('2026-06-19T10:00:00Z'));
  expect(next.eyebrow).toBe('Next show');
  expect(next.body).toContain('Starts Jun 19, 2026');
  expect(title('2027-02-01T10:00:00Z', 'crew')).toBe('No show is coming up');
});

it.each<[WorkspaceRole, string[]]>([
  ['owner', ['View report', 'Create next event']], ['organizer', ['Create event']], ['finance', ['View report']], ['crew', ['My assignments']],
])('offers the %s a report only when they can read it', (role, offered) => {
  expect(buildOperatorGuidance([closedEvent], 'workspace-1', role).actions.map((action) => action.label)).toEqual(offered);
});

it('links an owner without events to the form', () => {
  expect(buildOperatorGuidance([], 'workspace-1', 'owner').actions.some((action) => action.href === '#invite-member')).toBe(true);
});

it('creates an invitation, lists it and loads the development mailbox again', async () => {
  const reply = heldReply();
  const server = await open('owner', { [create]: reply.reply });
  const before = Number(inviteCount());
  expect(form().getByRole('status').textContent).toBe('');
  expect(form().getByRole('radio', { name: /Participant/ })).toHaveProperty('checked', true);
  await userEvent.click(form().getByRole('radio', { name: /Crew/ }));
  await userEvent.type(form().getByLabelText('Email'), 'new@example.com');
  await userEvent.click(form().getByRole('button', { name: 'Create invite' }));
  expect(form().getByLabelText('Email')).toHaveProperty('disabled', true);
  expect(form().getByRole('button', { name: 'Creating…' })).toBeTruthy();

  server.routes[outbox] = [email];
  reply.send(created);
  expect(await form().findByText('Invite created for new@example.com. Email is queued; delivery has not been confirmed.')).toBeTruthy();
  expect(form().getByLabelText('Email')).toHaveProperty('value', '');
  expect(server.sent(create)).toEqual([{ email: 'new@example.com', role: 'crew' }]);
  expect(inviteCount()).toBe(String(before + 1));
  expect(screen.getByText('new@example.com').closest('article')!.textContent).toContain('Pending');
  const mailbox = (await screen.findByText('Dev email outbox')).closest('section')!;
  expect(within(mailbox).getByRole('link', { name: 'Open invite' }).getAttribute('href')).toBe('/invite/token-9');
});

it.each([500, 403])('keeps the address and lists nothing new when the server answers %s', async (status) => {
  await open('owner', { [create]: refuse(status, 'could not create invite') });
  const before = inviteCount();
  await userEvent.type(form().getByLabelText('Email'), 'new@example.com');
  await userEvent.click(form().getByRole('button', { name: 'Create invite' }));
  expect((await screen.findByRole('alert')).textContent).toContain('could not create invite');
  expect(form().getByLabelText('Email')).toHaveProperty('value', 'new@example.com');
  expect(inviteCount()).toBe(before);
});
