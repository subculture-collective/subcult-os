// @vitest-environment jsdom
import { fireEvent, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import type { MemberDTO, WorkspaceRole } from '../domain';
import { fakeApi, pageText, refuse, renderAt } from '../test/dom';
import { MemberRolesView } from './MemberRolesView';

const read = 'GET /api/workspaces/workspace-a';
const path = (method: string) => `${method} /api/workspaces/workspace-a/members/membership-a`;
const member: MemberDTO = { id: 'membership-a', personId: 'person-a', email: 'synthetic@example.test', displayName: 'Synthetic member', role: 'crew', accessState: 'active' };

function workspace(role: WorkspaceRole, overrides: Partial<MemberDTO> = {}) {
  return { id: 'workspace-a', name: 'Synthetic workspace', role, members: [{ ...member, ...overrides }], invitations: [], blockedReason: null };
}

async function open(role: WorkspaceRole, overrides: Partial<MemberDTO> = {}, replies: Record<string, unknown> = {}) {
  const server = fakeApi({ [read]: workspace(role, overrides), ...replies });
  renderAt('/workspace/workspace-a/members', <MemberRolesView workspaceId="workspace-a" />);
  await screen.findByRole('heading', { name: 'Synthetic member' });
  return server;
}

describe('member role page authority', () => {
  it.each<WorkspaceRole>(['member', 'crew', 'door', 'finance', 'organizer'])('keeps %s access read-only', async (role) => {
    await open(role);
    expect(pageText()).toContain('read-only');
    expect(document.querySelector('form')).toBeNull();
    expect(screen.queryByRole('button', { name: /Remove/ })).toBeNull();
  });

  it('lets an owner review and assign each role but the old member role', async () => {
    const server = await open('owner', {}, { 'PATCH /api/workspaces/workspace-a/members/membership-a': { id: 'membership-a', role: 'door' } });
    const select = screen.getByLabelText('Role to assign');
    expect([...select.querySelectorAll('option')].map((option) => option.value)).toEqual(['owner', 'organizer', 'finance', 'door', 'crew', 'participant']);
    expect(pageText()).toContain('no door or finance permissions');
    expect(pageText()).toContain('Keep at least one active owner');
    expect(screen.getByRole('button', { name: 'Assign Crew role' })).toHaveProperty('disabled', true);
    await userEvent.selectOptions(select, 'door');
    server.routes[read] = workspace('owner', { role: 'door' });
    await userEvent.click(screen.getByRole('button', { name: 'Assign Door role' }));
    await waitFor(() => expect(screen.getByRole('status').textContent).toBe('Role saved. Current workspace access is shown below.'));
    expect(pageText()).toContain('Configured role: Door');
    expect(server.sent('PATCH /api/workspaces/workspace-a/members/membership-a')).toEqual([{ role: 'door' }]);
  });

  it.each<[string, Partial<MemberDTO>]>([
    ['expired', { accessState: 'expired' }],
    ['revoked', { accessState: 'revoked' }],
    ['unstated', { accessState: undefined }],
  ])('does not offer a role change as a way to restore %s access', async (_state, overrides) => {
    await open('owner', overrides);
    expect(screen.queryByLabelText('Role to assign')).toBeNull();
  });

  it('does not offer changes to a role it does not know', async () => {
    await open('owner', { role: 'future-role' as WorkspaceRole });
    expect(pageText()).toContain('Unknown role');
    expect(screen.queryByLabelText('Role to assign')).toBeNull();
  });

  it('lets access last through the last day an owner picks', async () => {
    const lastDay = '2099-12-31';
    const expiresAt = new Date(2099, 11, 31, 23, 59, 59).toISOString();
    const server = await open('owner', {}, { [path('PATCH')]: { id: 'membership-a', role: 'crew', expiresAt } });
    expect(screen.queryByRole('button', { name: 'Remove the end date' })).toBeNull();
    fireEvent.change(screen.getByLabelText('Last day of access (optional)'), { target: { value: lastDay } });
    server.routes[read] = workspace('owner', { expiresAt });
    await userEvent.click(screen.getByRole('button', { name: 'Save last day' }));
    await waitFor(() => expect(screen.getByRole('status').textContent).toContain('Last day saved. Current workspace access is shown below.'));
    expect(screen.getByLabelText('Last day of access (optional)')).toHaveProperty('value', lastDay);
    expect(pageText()).toContain('Access ends: Dec 31, 2099');

    server.routes[path('PATCH')] = { id: 'membership-a', role: 'crew' };
    server.routes[read] = workspace('owner');
    await userEvent.click(screen.getByRole('button', { name: 'Remove the end date' }));
    await waitFor(() => expect(screen.getByRole('status').textContent).toContain('End date removed. Current'));
    expect(server.sent(path('PATCH'))).toEqual([{ expiresAt }, { expiresAt: '' }]);
  });

  it('asks before it removes someone', async () => {
    const server = await open('owner', {}, { [path('DELETE')]: { ok: true } });
    await userEvent.click(screen.getByRole('button', { name: 'Remove from the workspace…' }));
    expect(pageText()).toContain('Remove Synthetic member? Their access ends now.');
    await userEvent.click(screen.getByRole('button', { name: 'Keep this person' }));
    expect(server.sent(path('DELETE'))).toEqual([]);

    await userEvent.click(screen.getByRole('button', { name: 'Remove from the workspace…' }));
    server.routes[read] = { ...workspace('owner'), members: [] };
    await userEvent.click(screen.getByRole('button', { name: 'Remove from the workspace' }));
    await waitFor(() => expect(screen.getByRole('status').textContent).toBe('Synthetic member removed. Current workspace access is shown below.'));
    expect(screen.queryByRole('heading', { name: 'Synthetic member' })).toBeNull();
  });

  it('keeps an owner without an end date, and says why the last one stays', async () => {
    await open('owner', { role: 'owner' }, { [path('DELETE')]: refuse(409, 'This is the only owner. Make someone else an owner first.') });
    expect(screen.queryByLabelText('Last day of access (optional)')).toBeNull();
    await userEvent.click(screen.getByRole('button', { name: 'Remove from the workspace…' }));
    await userEvent.click(screen.getByRole('button', { name: 'Remove from the workspace' }));
    await waitFor(() => expect(pageText()).toContain('This is the only owner.'));
    expect(screen.getByRole('heading', { name: 'Synthetic member' })).toBeTruthy();
  });

  it('says how to let a revoked person back in', async () => {
    await open('owner', { accessState: 'revoked' });
    expect(screen.queryByLabelText('Last day of access (optional)')).toBeNull();
    expect(pageText()).toContain('remove them and invite them again');
    expect(screen.getByRole('button', { name: 'Remove from the workspace…' })).toHaveProperty('disabled', false);
  });

  it('drops the roster when a refresh is refused', async () => {
    const server = await open('owner');
    server.routes[read] = refuse(403, 'forbidden');
    await userEvent.click(screen.getByRole('button', { name: 'Refresh workspace' }));
    await waitFor(() => expect(pageText()).toContain('Workspace role access is unavailable.'));
    expect(pageText()).not.toContain(member.email);
    expect(document.querySelector('form')).toBeNull();
    expect(screen.getByRole('button', { name: 'Refresh workspace' })).toHaveProperty('disabled', false);
  });
});
