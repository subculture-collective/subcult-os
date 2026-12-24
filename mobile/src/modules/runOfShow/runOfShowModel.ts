import type { EventStaffingItemDTO } from '@/api/types';
import { fromInputValue } from '@/modules/showTime/showTime';

export type RunOfShowFormState = {
	title: string;
	kind: EventStaffingItemDTO['kind'];
	notes: string;
	participantRequirements: string;
	startsAt: string;
	endsAt: string;
};

export type RunOfShowCreatePayload = {
	title: string;
	kind: EventStaffingItemDTO['kind'];
	notes: string;
	participantRequirements: string;
	startsAt: string | null;
	endsAt: string | null;
};

export type RunOfShowUpdatePayload = {
	title: string;
	notes: string;
	participantRequirements: string;
	startsAt?: string | null;
	clearStartsAt?: boolean;
	endsAt?: string | null;
	clearEndsAt?: boolean;
};

export function emptyRunOfShowForm(): RunOfShowFormState {
	return { title: '', kind: 'task', notes: '', participantRequirements: '', startsAt: '', endsAt: '' };
}

export function parseOptionalDateTime(value: string, timeZone: string | null): string | null | false {
	return value.trim() ? fromInputValue(value, timeZone) ?? false : null;
}

export function isRunOfShowTimeRangeValid(startsAt: string | null, endsAt: string | null) {
	if (!startsAt || !endsAt) return true;
	return new Date(endsAt).getTime() >= new Date(startsAt).getTime();
}

export function staffingStatusOrder(status: EventStaffingItemDTO['status']) {
	switch (status) {
		case 'open':
			return 0;
		case 'assigned':
			return 1;
		case 'completed':
			return 2;
		case 'cancelled':
			return 3;
	}
}

export function compareRunOfShowItems(left: EventStaffingItemDTO, right: EventStaffingItemDTO) {
	const statusDelta = staffingStatusOrder(left.status) - staffingStatusOrder(right.status);
	if (statusDelta !== 0) return statusDelta;

	const leftStarts = left.startsAt ? new Date(left.startsAt).getTime() : Number.POSITIVE_INFINITY;
	const rightStarts = right.startsAt ? new Date(right.startsAt).getTime() : Number.POSITIVE_INFINITY;
	if (leftStarts !== rightStarts) return leftStarts - rightStarts;

	const createdDelta = new Date(left.createdAt).getTime() - new Date(right.createdAt).getTime();
	if (createdDelta !== 0) return createdDelta;

	return left.id.localeCompare(right.id);
}

export function sortRunOfShowItems(items: EventStaffingItemDTO[]) {
	return [...items].sort(compareRunOfShowItems);
}

/** Puts an item that was just saved in its place, whether or not the list already has it. */
export function withRunOfShowItem(items: EventStaffingItemDTO[], saved: EventStaffingItemDTO) {
	return sortRunOfShowItems([...items.filter((item) => item.id !== saved.id), saved]);
}

/** What an item becomes when somebody opens it again. */
export function reopenedStaffingStatus(item: Pick<EventStaffingItemDTO, 'capacity' | 'filledCount'>): EventStaffingItemDTO['status'] {
	return item.filledCount >= item.capacity ? 'assigned' : 'open';
}

/** What cancelling an item does to the people who hold it. */
export function cancelStaffingQuestion(item: Pick<EventStaffingItemDTO, 'title' | 'claims'>) {
	const people = item.claims.length;
	if (people === 0) return `Cancel “${item.title}”?`;
	return `Cancel “${item.title}”? ${people === 1 ? 'One person loses their place' : `${people} people lose their places`}. Opening it again does not bring ${people === 1 ? 'it' : 'them'} back.`;
}

export function staffingStatusLabel(status: EventStaffingItemDTO['status']) {
	switch (status) {
		case 'open':
			return 'Open';
		case 'assigned':
			return 'Assigned';
		case 'completed':
			return 'Completed';
		case 'cancelled':
			return 'Cancelled';
}
}

export function staffingKindLabel(kind: EventStaffingItemDTO['kind']) {
	return kind === 'task' ? 'Task' : 'Shift';
}

export function buildCreateRunOfShowPayload(form: RunOfShowFormState, startsAt: string | null, endsAt: string | null): RunOfShowCreatePayload {
	return { title: form.title.trim(), kind: form.kind, notes: form.notes.trim(), participantRequirements: form.participantRequirements.trim(), startsAt, endsAt };
}

export function buildUpdateRunOfShowPayload(form: Pick<RunOfShowFormState, 'title' | 'notes' | 'participantRequirements'>, startsAt: string | null, endsAt: string | null): RunOfShowUpdatePayload {
	return {
		title: form.title.trim(),
		notes: form.notes.trim(),
		participantRequirements: form.participantRequirements.trim(),
		...(startsAt ? { startsAt } : { clearStartsAt: true }),
		...(endsAt ? { endsAt } : { clearEndsAt: true }),
	};
}

/**
 * The pill under a run-of-show item: the single assignee's name, or for an
 * item with more than one place how many are held (self-claimed places have
 * no single name). Falls back to the kind.
 */
export function staffingHolderLabel(item: Pick<EventStaffingItemDTO, 'kind' | 'assigneeName' | 'capacity' | 'filledCount'>): string {
	if (item.capacity > 1) {
		return `${item.filledCount}/${item.capacity} places`;
	}
	return item.assigneeName ?? item.kind;
}
