import { describe, expect, it } from 'vitest';
import type { CommitmentDTO, EventDTO, EventRoleDTO, EventStaffingItemDTO, EventTemplateDTO } from '../../domain';

import {
	buildStaffingMemberOptions,
	buildPayload,
	buildRoleNameById,
	buildStaffingCounts,
	buildStaffingGroups,
	buildCommitmentCounts,
	chooseStart,
	chooseTimeZone,
	emptyForm,
	formFromEvent,
	movesStart,
	formsMatch,
	formatDateTime,
	pricingSummary,
	reportEndOfNightCopy,
	settlementAdjustmentsEmptyCopy,
	settlementAdjustmentsLockedCopy,
	settlementLockedCopy,
	settlementStatusLabel,
	sortCommitments,
	sortTemplates,
} from './eventEditorModel';
import { fromInputValue, toInputValue, viewerTimeZone } from '../showTime/showTime';

function event(overrides: Partial<EventDTO> = {}): EventDTO {
	return {
		id: 'event-1',
		workspaceId: 'workspace-1',
		title: 'Night Market',
		endsAt: null,
		startsAt: '2026-06-18T10:15:00.000Z',
		timeZone: null,
		publicDescription: 'A late set.',
		locationDisplay: 'The Hall',
		imageUrl: null,
		canUploadImage: false,
		ticketAllocation: 100,
		pricingMode: 'free',
		ticketPriceCents: 0,
		ticketCurrency: 'usd',
		refundNote: '',
		refundPolicy: '',
		reservedCount: 26,
		checkedInCount: 20,
		staffingOpenCount: 1,
		staffingAssignedCount: 0,
		staffingCompletedCount: 0,
		staffingCancelledCount: 0,
		status: 'draft',
		publicSlug: null,
		cancelledAt: null,
		publicUrl: null,
		hiddenReason: null,
		...overrides,
	};
}

function staffingItem(overrides: Partial<EventStaffingItemDTO>): EventStaffingItemDTO {
	return {
		id: 'item-1',
		eventId: 'event-1',
		title: 'Task',
		kind: 'task',
		notes: '',
		participantRequirements: '',
		status: 'open',
		createdAt: '2026-06-18T09:00:00.000Z',
		updatedAt: '2026-06-18T09:00:00.000Z',
		capacity: 1,
		claimsOpen: false,
		releaseCutoffHours: 24,
		claimRoleIds: [],
		filledCount: 0,
		claims: [],
		...overrides,
	};
}

function commitment(overrides: Partial<CommitmentDTO>): CommitmentDTO {
	return {
		id: 'commitment-1',
		workspaceId: 'workspace-1',
		eventId: 'event-1',
		title: 'Check cables',
		description: 'Bring spares',
		status: 'open',
		createdByPersonId: 'person-1',
		createdAt: '2026-06-18T09:00:00.000Z',
		updatedAt: '2026-06-18T09:00:00.000Z',
		...overrides,
	};
}

function template(overrides: Partial<EventTemplateDTO>): EventTemplateDTO {
	return {
		id: 'template-1',
		workspaceId: 'workspace-1',
		name: 'Default',
		title: 'Night Market',
		publicDescription: 'A late set.',
		locationDisplay: 'The Hall',
		ticketAllocation: 100,
		pricingMode: 'free',
		ticketPriceCents: 0,
		ticketCurrency: 'usd',
		privateNotes: '',
		createdAt: '2026-06-18T09:00:00.000Z',
		updatedAt: '2026-06-18T09:00:00.000Z',
		...overrides,
	};
}

describe('event editor model helpers', () => {
	it.each(['2026-06-18T10:15:45.123456Z', '2026-11-01T07:30:45.123456Z', '2026-11-01T01:30:45.123456-05:00'])('preserves the exact hydrated start %s during an unrelated edit', startsAt => {
		const form = formFromEvent(event({ startsAt }));
		expect(buildPayload({ ...form, publicDescription: 'Updated description' }).startsAt).toBe(startsAt);
	});

	it('parses a deliberately changed start instead of retaining the hydrated source', () => {
		const form = formFromEvent(event({ startsAt: '2026-11-01T07:30:45.123456Z' }));
		const changed = toInputValue('2026-11-02T12:34:00Z', null);
		expect(buildPayload({ ...form, startsAt: changed }).startsAt).toBe(fromInputValue(changed, null));
		expect(buildPayload({ ...form, startsAt: changed }).startsAt).not.toBe(form.startsAtSource);
	});
	it('does not retain an invalid source when the current input is valid', () => {
		const form = { ...emptyForm(), startsAt: toInputValue('2026-11-02T12:34:00Z', null), startsAtSource: 'invalid' };
		expect(buildPayload(form).startsAt).toBe(fromInputValue(form.startsAt, null));
	});

	it('takes the shifts along only when a saved start moves', () => {
		const form = formFromEvent(event({ timeZone: 'America/Chicago', startsAt: '2026-06-14T01:00:00Z' }));
		expect(movesStart(form)).toBe(false);
		expect(buildPayload({ ...form, title: 'Renamed', moveShifts: false })).not.toHaveProperty('moveShifts');
		const later = { ...form, startsAt: '2026-06-20T20:00' };
		expect(movesStart(later)).toBe(true);
		expect(buildPayload(later).moveShifts).toBe(true);
		expect(buildPayload({ ...later, moveShifts: false }).moveShifts).toBe(false);
		expect(movesStart({ ...form, timeZone: 'America/New_York', startsAt: '2026-06-13T21:00' })).toBe(false);
		expect(movesStart({ ...form, startsAt: '' })).toBe(false);
		expect(movesStart({ ...emptyForm(), startsAt: '2026-06-20T20:00' })).toBe(false);
	});

	it('reads and writes the start and end where the show happens', () => {
		const saved = event({ timeZone: 'Pacific/Auckland', startsAt: '2026-06-13T23:00:00Z', endsAt: '2026-06-14T03:00:00Z' });
		const form = formFromEvent(saved);
		expect(form).toMatchObject({ startsAt: '2026-06-14T11:00', endsAt: '2026-06-14T15:00' });
		expect(buildPayload(form)).toMatchObject({ startsAt: saved.startsAt, endsAt: saved.endsAt, timeZone: 'Pacific/Auckland' });
		expect(buildPayload({ ...form, startsAt: '2026-06-14T12:00' })).toMatchObject({ startsAt: '2026-06-14T00:00:00.000Z', endsAt: saved.endsAt });
		expect(() => buildPayload({ ...form, startsAt: '2026-09-27T02:30' })).toThrow('This local time does not exist');
	});

	it('moves the show with a zone only when the event already had one', () => {
		const first = event({ startsAt: '2026-06-13T23:00:00Z', endsAt: '2026-06-14T03:00:00Z' });
		const chosen = chooseTimeZone(formFromEvent(first), 'Pacific/Auckland', first.timeZone);
		expect(chosen).toMatchObject({ startsAt: '2026-06-14T11:00', endsAt: '2026-06-14T15:00' });
		expect(buildPayload(chosen)).toMatchObject({ startsAt: first.startsAt, endsAt: first.endsAt, timeZone: 'Pacific/Auckland' });
		expect(formsMatch(chosen, formFromEvent(first))).toBe(false);
		expect(buildPayload(chooseTimeZone(chosen, '', first.timeZone))).not.toHaveProperty('timeZone');

		const other = chooseTimeZone(chosen, 'Asia/Tokyo', 'Pacific/Auckland');
		expect(other).toMatchObject({ startsAt: '2026-06-14T11:00', endsAt: '2026-06-14T15:00' });
		expect(buildPayload(other)).toMatchObject({ startsAt: '2026-06-14T02:00:00.000Z', endsAt: '2026-06-14T06:00:00.000Z' });

		const typed = chooseTimeZone({ ...formFromEvent(first), startsAt: '2026-06-20T20:00' }, 'Asia/Tokyo', null);
		expect(buildPayload(typed)).toMatchObject({ startsAt: '2026-06-20T11:00:00.000Z', endsAt: first.endsAt });
	});

	it('starts a new event where the organizer is', () => {
		const here = viewerTimeZone();
		expect(buildPayload({ ...emptyForm(), startsAt: '2026-06-20T20:00' })).toMatchObject({ timeZone: here, startsAt: fromInputValue('2026-06-20T20:00', here) });
	});

	it('builds form state and save payloads without drifting copy', () => {
		const source = event({ pricingMode: 'fixed', ticketPriceCents: 4250 });
		const form = formFromEvent(source);

		expect(fromInputValue(form.startsAt, null)).toBe(source.startsAt);
		expect(formsMatch(form, { ...form })).toBe(true);
		expect(formsMatch(form, { ...form, title: 'Changed' })).toBe(false);
		expect(buildPayload({ ...form, title: '  Updated title  ', publicDescription: '  Updated copy  ', locationDisplay: '  Upstairs ', ticketAllocation: ' 12 ', pricingMode: 'fixed', ticketPriceDollars: '12.34' })).toEqual({
			title: 'Updated title',
			startsAt: source.startsAt,
			endsAt: '',
			publicDescription: 'Updated copy',
			locationDisplay: 'Upstairs',
			ticketAllocation: 12,
			pricingMode: 'fixed',
			ticketPriceCents: 1234,
			ticketCurrency: 'usd',
			refundNote: '',
		});
		expect(formsMatch(form, { ...form, refundNote: 'Write to us.' })).toBe(false);
		expect(buildPayload({ ...form, refundNote: ' Write to us. ' }).refundNote).toBe('Write to us.');
		expect(buildPayload({ ...form, pricingMode: 'free', refundNote: 'Write to us.' })).not.toHaveProperty('refundNote');
		expect(emptyForm().pricingMode).toBe('free');
		// The planner decides how many tickets there are, so that nobody publishes a show with one.
		expect(emptyForm().ticketAllocation).toBe('');
		expect(toInputValue(source.startsAt, null)).toBe(form.startsAt);
		expect(pricingSummary(source)).toContain('USD');
		expect(reportEndOfNightCopy()).toBe('This is the end-of-night snapshot for the event.');
	});

	it('keeps settlement and report display copy stable', () => {
		expect(settlementStatusLabel('open')).toBe('open');
		expect(settlementStatusLabel('finalized')).toBe('finalized (locked)');
		expect(settlementLockedCopy('2026-06-18T12:00:00.000Z', 'Rae')).toBe(`Finalized on ${formatDateTime('2026-06-18T12:00:00.000Z')} by Rae.`);
		expect(settlementLockedCopy('2026-06-18T12:00:00.000Z', null)).toContain('by someone without a name.');
		expect(settlementLockedCopy(null, null)).toBe('Finalized.');
		expect(settlementAdjustmentsEmptyCopy()).toBe('No adjustments yet.');
		expect(settlementAdjustmentsLockedCopy()).toBe('Adjustments are locked after settlement finalization.');
	});

	it('derives role, staffing, and commitment summaries', () => {
		const roles: EventRoleDTO[] = [
			{ id: 'role-2', eventId: 'event-1', name: 'Runner', description: '', capacity: 1, public: true, active: true, createdAt: '2026-06-18T09:00:00.000Z', updatedAt: '2026-06-18T09:00:00.000Z' },
			{ id: 'role-1', eventId: 'event-1', name: 'Host', description: '', capacity: 1, public: true, active: true, createdAt: '2026-06-18T09:00:00.000Z', updatedAt: '2026-06-18T09:00:00.000Z' },
		];

		expect(Array.from(buildRoleNameById(roles).entries())).toEqual([
			['role-2', 'Runner'],
			['role-1', 'Host'],
		]);

		expect(buildStaffingCounts([
			staffingItem({ status: 'open' }),
			staffingItem({ id: 'item-2', status: 'assigned' }),
			staffingItem({ id: 'item-3', status: 'completed' }),
			staffingItem({ id: 'item-4', status: 'cancelled' }),
		])).toEqual({ open: 1, assigned: 1, completed: 1, cancelled: 1 });

		expect(buildStaffingGroups([
			staffingItem({ id: 'task-b', kind: 'task', title: 'B', createdAt: '2026-06-18T10:00:00.000Z' }),
			staffingItem({ id: 'shift-a', kind: 'shift', title: 'A', createdAt: '2026-06-18T08:00:00.000Z' }),
			staffingItem({ id: 'task-a', kind: 'task', title: 'A', createdAt: '2026-06-18T07:00:00.000Z' }),
		]).map((group) => ({ kind: group.kind, label: group.label, ids: group.items.map((item) => item.id) }))).toEqual([
			{ kind: 'task', label: 'Tasks', ids: ['task-a', 'task-b'] },
			{ kind: 'shift', label: 'Shifts', ids: ['shift-a'] },
		]);

		expect(buildCommitmentCounts([
			commitment({ status: 'open' }),
			commitment({ id: 'commitment-2', status: 'done' }),
			commitment({ id: 'commitment-3', status: 'cancelled' }),
		])).toEqual({ open: 1, done: 1, cancelled: 1 });
	});

	it('sorts commitments and templates in the expected order', () => {
		expect(sortCommitments([
			commitment({ id: 'done', status: 'done', dueAt: '2026-06-18T10:00:00.000Z', createdAt: '2026-06-18T08:00:00.000Z' }),
			commitment({ id: 'open-late', status: 'open', dueAt: '2026-06-18T11:00:00.000Z', createdAt: '2026-06-18T10:00:00.000Z' }),
			commitment({ id: 'open-early', status: 'open', dueAt: '2026-06-18T09:00:00.000Z', createdAt: '2026-06-18T09:00:00.000Z' }),
		]).map((item) => item.id)).toEqual(['open-early', 'open-late', 'done']);

		expect(sortTemplates([
			template({ id: 'b', name: 'Beta', createdAt: '2026-06-18T09:00:00.000Z' }),
			template({ id: 'a-new', name: 'Alpha', createdAt: '2026-06-18T10:00:00.000Z' }),
			template({ id: 'a-old', name: 'Alpha', createdAt: '2026-06-18T08:00:00.000Z' }),
		]).map((item) => item.id)).toEqual(['a-old', 'a-new', 'b']);
	});
});


describe('staffing member identity', () => {
	const member = { id: 'membership-a', personId: 'person-a', email: 'synthetic@example.test', displayName: 'Synthetic crew', role: 'crew' as const, accessState: 'active' as const };
	it('offers the person identity while retaining the roster membership identity', () => {
		expect(buildStaffingMemberOptions([member])).toEqual([{ value: 'member:person-a', label: 'Synthetic crew' }]);
		expect(member.id).toBe('membership-a');
	});
	it.each(['expired', 'revoked', undefined as never] as const)('does not offer an assignee with %s access', accessState => {
		expect(buildStaffingMemberOptions([{ ...member, accessState }])).toEqual([]);
	});
	it.each([undefined as never, '', ' '] as const)('does not substitute a membership ID for missing person identity %s', personId => {
		expect(buildStaffingMemberOptions([{ ...member, personId }])).toEqual([]);
	});
});


describe('optional event end', () => {
  it('retains the exact end instant through an unrelated edit', () => {
    const event = { title: 'Night', startsAt: '2026-11-01T06:30:45.123456Z', endsAt: '2026-11-01T07:30:45.654321Z', publicDescription: 'Description', locationDisplay: 'Venue', ticketAllocation: 10, pricingMode: 'free', ticketPriceCents: 0 } as EventDTO;
    const form = formFromEvent(event);
    expect(buildPayload({ ...form, title: 'Updated' }).endsAt).toBe(event.endsAt);
    expect(formsMatch(form, { ...form, endsAt: '' })).toBe(false);
    expect(buildPayload({ ...form, endsAt: '' }).endsAt).toBe('');
  });

  it('keeps the length of the show when it starts at another time', () => {
    const form = formFromEvent({ title: 'Night', startsAt: '2026-06-14T01:00:00Z', endsAt: '2026-06-14T05:00:00Z', timeZone: 'America/Chicago' } as EventDTO);
    // A field has no value while somebody types a date.
    const later = chooseStart(chooseStart(form, ''), '2026-06-20T21:30');
    expect(later).toMatchObject({ startsAt: '2026-06-20T21:30', endsAt: '2026-06-21T01:30' });
    expect(chooseStart({ ...later, endsAt: '2026-06-21T03:00' }, '2026-06-21T20:00').endsAt).toBe('2026-06-21T03:00');
    expect(chooseStart({ ...form, endsAt: '' }, '2026-06-20T21:30').endsAt).toBe('');
    expect(chooseStart({ ...emptyForm(), endsAt: '2026-06-21T03:00' }, '2026-06-20T21:30').endsAt).toBe('2026-06-21T03:00');
  });
});
