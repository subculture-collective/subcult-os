import { describe, expect, it } from 'vitest';
import type { EventStaffingItemDTO } from '@/api/types';

import {
	buildCreateRunOfShowPayload,
	buildUpdateRunOfShowPayload,
	cancelStaffingQuestion,
	isRunOfShowTimeRangeValid,
	movedStaffingNote,
	parseOptionalDateTime,
	reopenedStaffingStatus,
	sortRunOfShowItems,
	staffingHolderLabel,
	staffingKindLabel,
	staffingStatusLabel,
	withRunOfShowItem,
} from './runOfShowModel';

// What the server sends for an item with one place and nobody on it.
const onePlace = { capacity: 1, claimsOpen: false, releaseCutoffHours: 0, claimRoleIds: [], filledCount: 0, claims: [] };

describe('runOfShowModel', () => {
	it('parses optional datetimes', () => {
		expect(parseOptionalDateTime(' ', 'America/New_York')).toBeNull();
		expect(parseOptionalDateTime('not a date', 'America/New_York')).toBe(false);
		expect(parseOptionalDateTime('2026-06-18 09:30', 'America/New_York')).toBe('2026-06-18T13:30:00.000Z');
		// The second 1:30 of the night when the clocks go back, with seconds, stays what it is unless somebody types another time.
		expect(parseOptionalDateTime('2026-11-01 01:30', 'America/New_York', '2026-11-01T06:30:20Z')).toBe('2026-11-01T06:30:20Z');
		expect(parseOptionalDateTime('2026-11-01 03:00', 'America/New_York', '2026-11-01T06:30:20Z')).toBe('2026-11-01T08:00:00.000Z');
		expect(parseOptionalDateTime('2026-06-18 09:30', null)).toBe(new Date('2026-06-18T09:30').toISOString());
	});

	it('sorts staffing items by status then time then id', () => {
		const items = sortRunOfShowItems([
			{ id: 'b', eventId: 'event-1', title: 'B', kind: 'task', notes: '', participantRequirements: '', startsAt: '2026-06-18T10:00:00.000Z', status: 'assigned', createdAt: '2026-06-18T09:00:00.000Z', updatedAt: '2026-06-18T09:00:00.000Z', ...onePlace },
			{ id: 'a', eventId: 'event-1', title: 'A', kind: 'task', notes: '', participantRequirements: '', status: 'open', createdAt: '2026-06-18T09:00:00.000Z', updatedAt: '2026-06-18T09:00:00.000Z', ...onePlace },
		]);

		expect(items.map((item) => item.id)).toEqual(['a', 'b']);
	});

	it('puts a saved item in its place, once', () => {
		const items: EventStaffingItemDTO[] = [
			{ id: 'late', eventId: 'event-1', title: 'Late', kind: 'task', notes: '', participantRequirements: '', startsAt: '2026-06-18T12:00:00.000Z', status: 'open', createdAt: '2026-06-18T09:00:00.000Z', updatedAt: '2026-06-18T09:00:00.000Z', ...onePlace },
			{ id: 'early', eventId: 'event-1', title: 'Early', kind: 'task', notes: '', participantRequirements: '', startsAt: '2026-06-18T10:00:00.000Z', status: 'assigned', createdAt: '2026-06-18T09:00:00.000Z', updatedAt: '2026-06-18T09:00:00.000Z', ...onePlace },
		];
		const updated = withRunOfShowItem(items, { ...items[0], status: 'completed', updatedAt: '2026-06-18T10:00:00.000Z' });

		expect(updated.map((item) => item.id)).toEqual(['early', 'late']);
		expect(updated[1].status).toBe('completed');
		expect(withRunOfShowItem(updated, { ...items[0], id: 'new' }).map((item) => item.id)).toEqual(['new', 'early', 'late']);
	});

	it('opens an item again as full only when every place is held', () => {
		expect(reopenedStaffingStatus({ capacity: 1, filledCount: 0 })).toBe('open');
		expect(reopenedStaffingStatus({ capacity: 3, filledCount: 2 })).toBe('open');
		expect(reopenedStaffingStatus({ capacity: 2, filledCount: 2 })).toBe('assigned');
	});

	it('says who loses a place before an item is cancelled', () => {
		const now = Date.parse('2026-06-18T12:00:00Z');
		const claim = { id: 'c', personId: 'p', name: 'Ada', source: 'self' as const, createdAt: '2026-06-18T09:00:00.000Z' };
		const doors = { title: 'Doors', status: 'open' as const, startsAt: '2026-06-18T13:00:00Z', filledCount: 0, claims: [] };
		expect(cancelStaffingQuestion(doors, now)).toBe('Cancel “Doors”?');
		expect(cancelStaffingQuestion({ ...doors, filledCount: 1 }, now)).toBe('Cancel “Doors”? One person loses their place and gets an email.');
		expect(cancelStaffingQuestion({ ...doors, filledCount: 1, claims: [claim] }, now)).toBe('Cancel “Doors”? One person loses their place and gets an email. Opening it again does not bring them back.');
		expect(cancelStaffingQuestion({ ...doors, filledCount: 3, claims: [claim, claim] }, now)).toBe('Cancel “Doors”? 3 people lose their place and get an email. Opening it again brings back only the assigned person.');
		expect(cancelStaffingQuestion({ ...doors, startsAt: undefined, filledCount: 1 }, now)).toContain('gets an email');
		// Nobody is told about an item that has started or is completed.
		expect(cancelStaffingQuestion({ ...doors, startsAt: '2026-06-18T12:00:00Z', filledCount: 2, claims: [claim, claim] }, now)).toBe('Cancel “Doors”? 2 people lose their place. Opening it again does not bring them back.');
		expect(cancelStaffingQuestion({ ...doors, status: 'completed', filledCount: 1 }, now)).toBe('Cancel “Doors”? One person loses their place.');
	});

	it('says who is told that an item moves', () => {
		const now = Date.parse('2026-06-18T12:00:00Z');
		const doors = { status: 'assigned' as const, startsAt: '2026-06-18T18:00:00Z', endsAt: '2026-06-18T21:00:00Z', filledCount: 1 };
		const later = ['2026-06-18T19:00:00Z', '2026-06-18T21:00:00Z'] as const;
		expect(movedStaffingNote(doors, ...later, now)).toBe('The person on it gets an email about the new time.');
		expect(movedStaffingNote({ ...doors, filledCount: 3 }, '2026-06-18T18:00:00Z', null, now)).toBe('The 3 people on it get an email about the new time.');
		expect(movedStaffingNote({ ...doors, startsAt: undefined, endsAt: undefined }, ...later, now)).toContain('gets an email');
		// Nothing moves, nobody is on it, it is over, or it starts in the past.
		expect(movedStaffingNote(doors, '2026-06-18T18:00:00Z', '2026-06-18T21:00:00Z', now)).toBeNull();
		expect(movedStaffingNote({ ...doors, filledCount: 0 }, ...later, now)).toBeNull();
		expect(movedStaffingNote({ ...doors, status: 'completed' }, ...later, now)).toBeNull();
		expect(movedStaffingNote({ ...doors, status: 'cancelled' }, ...later, now)).toBeNull();
		expect(movedStaffingNote(doors, '2026-06-18T12:00:00Z', '2026-06-18T21:00:00Z', now)).toBeNull();
	});

	it('builds create and update payloads', () => {
		expect(buildCreateRunOfShowPayload({ title: ' Setup ', kind: 'task', notes: ' Notes ', participantRequirements: ' Bring ID ', startsAt: '', endsAt: '' }, null, null)).toEqual({
			title: 'Setup',
			kind: 'task',
			notes: 'Notes',
			participantRequirements: 'Bring ID',
			startsAt: null,
			endsAt: null,
		});
		expect(buildUpdateRunOfShowPayload({ title: ' Wrap ', notes: ' Done ', participantRequirements: ' Earplugs ' }, '2026-06-18T10:00:00.000Z', null)).toEqual({
			title: 'Wrap',
			notes: 'Done',
			participantRequirements: 'Earplugs',
			startsAt: '2026-06-18T10:00:00.000Z',
			clearEndsAt: true,
		});
	});

	it('labels statuses and time ranges', () => {
		expect(staffingStatusLabel('open')).toBe('Open');
		expect(staffingKindLabel('shift')).toBe('Shift');
		expect(isRunOfShowTimeRangeValid('2026-06-18T09:00:00.000Z', '2026-06-18T10:00:00.000Z')).toBe(true);
		expect(isRunOfShowTimeRangeValid('2026-06-18T10:00:00.000Z', '2026-06-18T09:00:00.000Z')).toBe(false);
	});
});

describe('staffingHolderLabel', () => {
	it('names the single assignee or falls back to the kind', () => {
		expect(staffingHolderLabel({ kind: 'shift', assigneeName: 'Sam', capacity: 1, filledCount: 1 })).toBe('Sam');
		expect(staffingHolderLabel({ kind: 'task', capacity: 1, filledCount: 0 })).toBe('task');
	});

	it('counts held places on a multi-place shift', () => {
		expect(staffingHolderLabel({ kind: 'shift', assigneeName: 'Sam', capacity: 3, filledCount: 2 })).toBe('2/3 places');
		expect(staffingHolderLabel({ kind: 'shift', capacity: 2, filledCount: 0 })).toBe('0/2 places');
	});

	it('reads a shift people claimed, which has no single assignee', () => {
		// As the server sends it: empty fields are left out, not null.
		const shift: EventStaffingItemDTO = {
			id: 'shift-1', eventId: 'event-1', title: 'Door', kind: 'shift', notes: '', participantRequirements: '',
			startsAt: '2026-06-18T18:00:00Z', status: 'open', createdAt: '2026-06-18T09:00:00Z', updatedAt: '2026-06-18T09:00:00Z',
			capacity: 2, claimsOpen: true, releaseCutoffHours: 24, claimRoleIds: [], filledCount: 1,
			claims: [{ id: 'claim-1', personId: 'person-1', name: 'Sam', source: 'self', createdAt: '2026-06-18T09:00:00Z' }],
		};
		expect(staffingHolderLabel(shift)).toBe('1/2 places');
		expect(sortRunOfShowItems([{ ...shift, id: 'untimed', startsAt: undefined }, shift]).map((item) => item.id)).toEqual(['shift-1', 'untimed']);
	});
});
