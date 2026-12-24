import { describe, expect, it } from 'vitest';
import type { EventStaffingItemDTO } from '../../domain';

import {
	buildCreateRunOfShowPayload,
	buildUpdateRunOfShowPayload,
	emptyRunOfShowForm,
	isRunOfShowTimeRangeValid,
	staffingKindLabel,
	staffingStatusLabel,
	staffingWindowLabel,
	sortRunOfShowItems,
} from './runOfShowModel';

function staffingItem(overrides: Partial<EventStaffingItemDTO>): EventStaffingItemDTO {
	return {
		id: 'item',
		eventId: 'event',
		title: 'Task',
		kind: 'task',
		notes: '',
		participantRequirements: '',
		status: 'open',
		createdAt: '2026-06-18T09:00:00Z',
		updatedAt: '2026-06-18T09:00:00Z',
		capacity: 1,
		claimsOpen: false,
		releaseCutoffHours: 24,
		claimRoleIds: [],
		filledCount: 0,
		claims: [],
		...overrides,
	};
}

describe('run of show helpers', () => {
	it('normalizes copy helpers', () => {
		expect(emptyRunOfShowForm().kind).toBe('task');
		expect(staffingStatusLabel('assigned')).toBe('Assigned');
		expect(staffingKindLabel('shift')).toBe('Shift');
	});

	it('says when an item is in the zone of the show', () => {
		const label = (times: Partial<EventStaffingItemDTO>) => staffingWindowLabel(staffingItem(times), 'America/New_York');
		const startsAt = '2026-06-19T00:00:00Z', endsAt = '2026-06-19T05:30:00Z';
		expect(label({ startsAt, endsAt })).toBe('Jun 18, 2026, 8:00 PM EDT → Jun 19, 2026, 1:30 AM EDT');
		expect(label({ startsAt })).toBe('Starts Jun 18, 2026, 8:00 PM EDT');
		expect(label({ endsAt })).toBe('Ends Jun 19, 2026, 1:30 AM EDT');
		expect(label({})).toBe('No time window set');
	});

	it('sorts by status, start time, created time, then id', () => {
		const items = sortRunOfShowItems([
			staffingItem({ id: 'completed-earliest', status: 'completed', startsAt: '2026-06-18T08:00:00Z', createdAt: '2026-06-18T08:00:00Z' }),
			staffingItem({ id: 'assigned-earliest', status: 'assigned', startsAt: '2026-06-18T07:00:00Z', createdAt: '2026-06-18T07:00:00Z' }),
			staffingItem({ id: 'open-no-start', status: 'open', startsAt: undefined, createdAt: '2026-06-18T09:00:00Z' }),
			staffingItem({ id: 'open-later', status: 'open', startsAt: '2026-06-18T10:00:00Z', createdAt: '2026-06-18T08:00:00Z' }),
			staffingItem({ id: 'open-earlier-created-b', status: 'open', startsAt: '2026-06-18T09:00:00Z', createdAt: '2026-06-18T08:00:00Z' }),
			staffingItem({ id: 'open-earlier-created-a', status: 'open', startsAt: '2026-06-18T09:00:00Z', createdAt: '2026-06-18T07:00:00Z' }),
			staffingItem({ id: 'open-same-a', status: 'open', startsAt: '2026-06-18T09:00:00Z', createdAt: '2026-06-18T07:00:00Z' }),
		]);

		expect(items.map((item) => item.id)).toEqual([
			'open-earlier-created-a',
			'open-same-a',
			'open-earlier-created-b',
			'open-later',
			'open-no-start',
			'assigned-earliest',
			'completed-earliest',
		]);
	});

	it('builds payloads without imposing web time-range validation', () => {
		expect(isRunOfShowTimeRangeValid('2026-06-18T10:00:00.000Z', '2026-06-18T11:00:00.000Z')).toBe(true);
		expect(isRunOfShowTimeRangeValid('2026-06-18T11:00:00.000Z', '2026-06-18T10:00:00.000Z')).toBe(false);
		expect(buildCreateRunOfShowPayload({ title: '  Call sheet ', kind: 'shift', notes: '  Bring radios ', participantRequirements: '  Wear black ', startsAt: '', endsAt: '' }, null, null)).toEqual({ title: 'Call sheet', kind: 'shift', notes: 'Bring radios', participantRequirements: 'Wear black', startsAt: null, endsAt: null });
		expect(buildCreateRunOfShowPayload({ title: ' Reverse ', kind: 'task', notes: '', participantRequirements: '', startsAt: '', endsAt: '' }, '2026-06-18T11:00:00.000Z', '2026-06-18T10:00:00.000Z')).toEqual({ title: 'Reverse', kind: 'task', notes: '', participantRequirements: '', startsAt: '2026-06-18T11:00:00.000Z', endsAt: '2026-06-18T10:00:00.000Z' });
		expect(buildUpdateRunOfShowPayload({ title: '  Update ', notes: '  Keep ', participantRequirements: '  Bring ID ' }, '2026-06-18T10:00:00.000Z', null)).toEqual({ title: 'Update', notes: 'Keep', participantRequirements: 'Bring ID', startsAt: '2026-06-18T10:00:00.000Z', clearEndsAt: true });
	});
});
