import { api, deleteJSON, patchJSON } from '../../api';
import type { CurrentWorkspaceDTO, MemberAuthorityDTO, WorkspaceRole } from '../../domain';

export const assignableMemberRoles = ['owner', 'organizer', 'finance', 'door', 'crew', 'participant'] as const;
export type AssignableMemberRole = typeof assignableMemberRoles[number];

export function isAssignableMemberRole(role: string): role is AssignableMemberRole {
  return assignableMemberRoles.some(candidate => candidate === role);
}

export function editableMemberRole(role: WorkspaceRole): AssignableMemberRole | null {
  return role === 'member' ? 'crew' : isAssignableMemberRole(role) ? role : null;
}

export async function loadMemberRoleWorkspace(workspaceId: string) {
  const workspace = await api<CurrentWorkspaceDTO>(`/api/workspaces/${encodeURIComponent(workspaceId)}`);
  if (workspace.id !== workspaceId || !Array.isArray(workspace.members)) {
    throw new Error('Workspace response did not match this role-management page.');
  }
  return workspace;
}

function memberPath(workspaceId: string, memberId: string) {
  return `/api/workspaces/${encodeURIComponent(workspaceId)}/members/${encodeURIComponent(memberId)}`;
}

export async function changeWorkspaceMemberRole(workspaceId: string, memberId: string, role: string) {
  if (!isAssignableMemberRole(role)) throw new Error('Select an assignable workspace role.');
  // Role-only: do not clear expiry or imply that revoked access is restored.
  const receipt = await patchJSON<MemberAuthorityDTO>(memberPath(workspaceId, memberId), { role });
  if (receipt.id !== memberId || receipt.role !== role) {
    throw new Error('Role response did not match this membership and requested role.');
  }
  return receipt;
}

/** Sets when access ends. Null lets it last until an owner changes it. */
export async function changeWorkspaceMemberEnd(workspaceId: string, memberId: string, expiresAt: string | null) {
  const receipt = await patchJSON<MemberAuthorityDTO>(memberPath(workspaceId, memberId), { expiresAt: expiresAt ?? '' });
  const saved = receipt.expiresAt ? Date.parse(receipt.expiresAt) : null;
  if (receipt.id !== memberId || saved !== (expiresAt ? Date.parse(expiresAt) : null)) {
    throw new Error('The response did not match this membership and end date.');
  }
}

export async function removeWorkspaceMember(workspaceId: string, memberId: string) {
  await deleteJSON(memberPath(workspaceId, memberId));
}

/** The day an instant falls on here, as a date input holds it. */
export function localDay(instant: Date) {
  return `${instant.getFullYear()}-${String(instant.getMonth() + 1).padStart(2, '0')}-${String(instant.getDate()).padStart(2, '0')}`;
}

/** Someone keeps access through the whole of their last day. */
export function endOfDay(day: string) {
  return new Date(`${day}T23:59:59`).toISOString();
}
