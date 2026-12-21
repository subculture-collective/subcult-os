// @vitest-environment jsdom
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import type { MemberDTO, WorkspaceRole } from '../domain';
import { fakeApi, pageText, refuse, renderAt } from '../test/dom';
import { MemberRolesView } from './MemberRolesView';

const read = 'GET /api/workspaces/workspace-a';
const member: MemberDTO = { id: 'membership-a', personId: 'person-a', email: 'synthetic@example.test', displayName: 'Synthetic member', role: 'crew', accessState: 'active' };

function workspace(role: WorkspaceRole, overrides: Partial<MemberDTO> = {}) {
  return { id: 'workspace-a', name: 'Synthetic workspace', role, members: [{ ...member, ...overrides }], invitations: [] };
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
    expect(document.querySelector('form')).toBeNull();
  });

  it('does not offer changes to a role it does not know', async () => {
    await open('owner', { role: 'future-role' as WorkspaceRole });
    expect(pageText()).toContain('Unknown role');
    expect(document.querySelector('form')).toBeNull();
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
