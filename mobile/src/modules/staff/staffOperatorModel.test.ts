import { describe, expect, it } from 'vitest';

import { canCoordinate, canManageCrew, canRunDoor, nextSelectedEvent, operatorWorkspaces, selectedEventLabel, selectedWorkspaceLabel, staffSelectionEmptyCopy, staffSelectionReady, workspaceOfEvent } from './staffOperatorModel';

describe('staffOperatorModel', () => {
	const workspace = { id: 'workspace-1', name: 'Main Workspace', role: 'owner' } as const;
	const event = { id: 'event-1', title: 'Night Market' } as never;

	it('labels selected Workspace and Event', () => {
		expect(selectedWorkspaceLabel(workspace)).toBe('Main Workspace');
		expect(selectedWorkspaceLabel(null)).toBe('Select a Workspace');
		expect(selectedEventLabel(event)).toBe('Night Market');
		expect(selectedEventLabel(null)).toBe('Select an Event');
	});

	it('reports readiness only when Workspace and Event are selected', () => {
		expect(staffSelectionReady(workspace, event)).toBe(true);
		expect(staffSelectionReady(workspace, null)).toBe(false);
		expect(staffSelectionReady(null, event)).toBe(false);
	});

	it('chooses the persisted Event when still available', () => {
		const events = [{ id: 'event-1', title: 'One' }, { id: 'event-2', title: 'Two' }] as never[];
		expect(nextSelectedEvent('event-2', events)?.id).toBe('event-2');
		expect(nextSelectedEvent('missing', events)?.id).toBe('event-1');
		expect(nextSelectedEvent(null, [])).toBeNull();
	});

	it('keeps empty-state copy stable', () => {
		expect(staffSelectionEmptyCopy([], [])).toBe('No Workspaces available for this account.');
		expect(staffSelectionEmptyCopy([workspace], [])).toBe('No Events available in this Workspace yet.');
	});
	it('leaves participant workspaces out of the operator picker', () => {
		const crew = { id: 'w1', name: 'Main', role: 'crew' as const };
		const participant = { id: 'w2', name: 'Guest', role: 'participant' as const };
		expect(operatorWorkspaces([participant, crew])).toEqual([crew]);
	});
	it('offers planning screens only to owners and organizers', () => {
		for (const role of ['owner', 'organizer'] as const) expect(canCoordinate({ id: 'w', name: 'W', role })).toBe(true);
		for (const role of ['crew', 'member', 'door', 'finance', 'participant'] as const) expect(canCoordinate({ id: 'w', name: 'W', role })).toBe(false);
		expect(canCoordinate(null)).toBe(false);
	});
	it('offers the door to its own role and the owner, and shifts and roles to the owner', () => {
		const who = (allowed: typeof canRunDoor) => (['owner', 'organizer', 'finance', 'door', 'crew', 'member', 'participant'] as const).filter((role) => allowed({ id: 'w', name: 'W', role }));
		expect(who(canRunDoor)).toEqual(['owner', 'door']);
		expect(who(canManageCrew)).toEqual(['owner']);
		expect(canRunDoor(null) || canManageCrew(null)).toBe(false);
	});
	it('knows which Workspace an Event belongs to', () => {
		expect(workspaceOfEvent([workspace], { workspaceId: 'workspace-1' })).toBe(workspace);
		expect(workspaceOfEvent([workspace], { workspaceId: 'another' })).toBeNull();
		expect(workspaceOfEvent(undefined, null)).toBeNull();
	});
});
