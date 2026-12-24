import type { WorkspaceRole } from '../../domain';

const labels: Record<WorkspaceRole, string> = {
  owner: 'Owner', organizer: 'Organizer', finance: 'Finance', door: 'Door', crew: 'Crew', member: 'Crew', participant: 'Participant',
};
const hints: Record<WorkspaceRole, string> = {
  owner: 'Manage members, events, door operations and finances.',
  organizer: 'Plan events and manage day-to-day coordination. An owner publishes and closes them.',
  finance: 'Manage settlement and payment records.',
  door: 'Look up tickets and check in guests.',
  crew: 'Help with event work; no door or finance permissions.',
  member: 'Help with event work; no door or finance permissions.',
  participant: 'See their own shifts and claim open places; no event, crew or contact data.',
};
type Viewer = WorkspaceRole | undefined;

// Which buttons a page offers. The server decides again, in authority.go.
export function canPlanEvents(role: Viewer) {
  return role === 'owner' || role === 'organizer';
}
export function canWorkDoor(role: Viewer) {
  return role === 'owner' || role === 'door';
}
/** Publishing an event, and what ends it. */
export function canPublishEvents(role: Viewer) {
  return role === 'owner';
}

/** What an invited person can do, said to them. */
export function invitedAccess(role: string) {
  return role === 'participant' ? 'You can see your own shifts and pick up open ones.' : 'You can see its events and your own shifts.';
}
export function roleLabel(role: string) {
  return Object.hasOwn(labels, role) ? labels[role as WorkspaceRole] : 'Unknown role';
}
export function roleHint(role: string) {
  return Object.hasOwn(hints, role) ? hints[role as WorkspaceRole] : 'Reload the workspace to check this role.';
}
