import { afterEach, describe, expect, it, vi } from 'vitest';
import type { EventDTO } from '../../domain';
import {
	archiveLearningLoopCopy,
	commitmentStatusLabel,
	commitmentStatusTone,
	eventCountLabel,
	eventStatusLabel,
	eventStatusSummary,
	eventStatusSurface,
	eventStatusTone,
	getRequestedArchiveQuery,
	getRequestedWorkspaceId,
	normalizeCurrentWorkspace,
	parseTagList,
	sortCommitments,
	sortContacts,
	sortTemplates,
	staffingStatusCopy,
} from './workspaceModel';

afterEach(() => {
	vi.unstubAllGlobals();
});

describe('workspace model helpers', () => {
	it('treats missing collections as empty', () => {
		const workspace = normalizeCurrentWorkspace({ id: 'workspace-1', name: 'Signal Collective', role: 'owner', members: null, invitations: null, blockedReason: null });
		expect(workspace.members).toEqual([]);
		expect(workspace.invitations).toEqual([]);
	});

	it('sorts templates, contacts, and commitments consistently', () => {
		expect(
			sortTemplates([
				{ id: 'template-b', name: 'Bravo', createdAt: '2026-06-13T20:05:00.000Z' } as never,
				{ id: 'template-a', name: 'Alpha', createdAt: '2026-06-13T20:10:00.000Z' } as never,
				{ id: 'template-a-old', name: 'Alpha', createdAt: '2026-06-13T20:00:00.000Z' } as never,
			]).map((template) => template.id),
		).toEqual(['template-a-old', 'template-a', 'template-b']);

		expect(
			sortContacts([
				{ id: 'contact-b', displayName: 'Bravo', createdAt: '2026-06-13T20:05:00.000Z' } as never,
				{ id: 'contact-a', displayName: 'Alpha', createdAt: '2026-06-13T20:10:00.000Z' } as never,
				{ id: 'contact-a-old', displayName: 'Alpha', createdAt: '2026-06-13T20:00:00.000Z' } as never,
			]).map((contact) => contact.id),
		).toEqual(['contact-a-old', 'contact-a', 'contact-b']);

		expect(
			sortCommitments([
				{ id: 'done', status: 'done', dueAt: '2026-06-14T00:00:00.000Z', createdAt: '2026-06-13T20:05:00.000Z' } as never,
				{ id: 'open-late', status: 'open', dueAt: '2026-06-14T03:00:00.000Z', createdAt: '2026-06-13T20:10:00.000Z' } as never,
				{ id: 'open-early', status: 'open', dueAt: '2026-06-13T23:00:00.000Z', createdAt: '2026-06-13T20:00:00.000Z' } as never,
			]).map((commitment) => commitment.id),
		).toEqual(['open-early', 'open-late', 'done']);
	});

	it('derives counts, labels, and staffing copy', () => {
		expect(eventCountLabel({ reservedCount: 7, checkedInCount: 3 } as never)).toBe('Reserved 7 / Checked in 3');
		expect(eventStatusLabel('published')).toBe('Live');
		expect(eventStatusLabel('postponed')).toBe('Postponed');
		expect(eventStatusLabel('end_of_night')).toBe('Closed');
		const summary = (status: EventDTO['status'], hour: string, owner = true) => eventStatusSummary({ status, startsAt: '2026-06-18T20:00:00Z', endsAt: '2026-06-19T02:00:00Z' }, owner, Date.parse(`2026-06-${hour}:00:00Z`));
		expect(summary('draft', '18T21')).toBe('Draft. Not public yet. Publish it when it is ready.');
		expect(summary('published', '18T19')).toBe('Published. Guests can get tickets.');
		expect(summary('published', '18T21')).toBe('On now. Run End of Night when the room clears.');
		expect(summary('published', '19T03')).toBe('The show is over. Tickets are no longer on sale. Run End of Night to close it.');
		expect(summary('published', '19T03', false)).toBe('The show is over. Tickets are no longer on sale.');
		expect(summary('postponed', '18T19', false)).toBe('Postponed. It has no new date yet.');
		expect(summary('end_of_night', '18T21')).toBe('Closed out. The report is ready.');
		expect(eventStatusTone('published')).toBe('border-status-success/25 bg-status-surface-success text-status-success');
		expect(eventStatusSurface('end_of_night')).toBe('border-status-info/20 bg-status-surface-info');
		expect(staffingStatusCopy({ staffingOpenCount: 0, staffingAssignedCount: 0, staffingCompletedCount: 0, staffingCancelledCount: 0 } as never)).toBe('No staffing items yet.');
		expect(staffingStatusCopy({ staffingOpenCount: 1, staffingAssignedCount: 0, staffingCompletedCount: 0, staffingCancelledCount: 0 } as never)).toBe('Unresolved staffing remains before closeout.');
		expect(staffingStatusCopy({ staffingOpenCount: 0, staffingAssignedCount: 0, staffingCompletedCount: 2, staffingCancelledCount: 1 } as never)).toBe('All staffing complete.');
		expect(commitmentStatusLabel('open')).toBe('Open');
		expect(commitmentStatusTone('done')).toContain('status-success');
		expect(archiveLearningLoopCopy([])).toBe('Closed events are archived here, private to the workspace.');
	});

	it('reads workspace and archive query params', () => {
		vi.stubGlobal('window', { location: { search: '?workspaceId=workspace-1&q=doors' } });

		expect(getRequestedWorkspaceId()).toBe('workspace-1');
		expect(getRequestedArchiveQuery()).toBe('doors');
	});

	it('splits tags on commas and drops blanks and repeats', () => {
		expect(parseTagList(' door, Trusted,, DOOR ,trusted')).toEqual(['door', 'Trusted']);
	});
});
