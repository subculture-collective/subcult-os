import type { EventStaffingItemDTO } from '../../domain';
import { formatShowTime, fromInputValue, toInputValue } from '../showTime/showTime';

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

/** An item as the fields of a form show it. */
export function editRunOfShowForm(item: EventStaffingItemDTO, timeZone: string | null): RunOfShowFormState {
	return {
		title: item.title,
		kind: item.kind,
		notes: item.notes,
		participantRequirements: item.participantRequirements,
		startsAt: item.startsAt ? toInputValue(item.startsAt, timeZone) : '',
		endsAt: item.endsAt ? toInputValue(item.endsAt, timeZone) : '',
	};
}

/**
 * The times in the form. A field that still shows the time of the item keeps that exact time, because the
 * field knows no seconds and not which of two equal clock times it was.
 */
export function editedStaffingTimes(form: Pick<RunOfShowFormState, 'startsAt' | 'endsAt'>, item: Pick<EventStaffingItemDTO, 'startsAt' | 'endsAt'>, timeZone: string | null) {
	const time = (typed: string, stored?: string) => {
		if (!typed) return null;
		return stored && typed === toInputValue(stored, timeZone) ? stored : fromInputValue(typed, timeZone);
	};
	return { startsAt: time(form.startsAt, item.startsAt), endsAt: time(form.endsAt, item.endsAt) };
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

/** Asks before an item is cancelled, and says what that means for the people on it. */
export function cancelStaffingQuestion(item: Pick<EventStaffingItemDTO, 'title' | 'status' | 'startsAt' | 'filledCount' | 'claims'>, now = Date.now()) {
	const question = `Cancel “${item.title}”?`;
	const people = item.filledCount;
	if (people === 0) return question;
	// The server tells nobody about an item that has started or is completed.
	const told = item.status !== 'completed' && (!item.startsAt || Date.parse(item.startsAt) > now);
	const lose = people === 1
		? `One person loses their place${told ? ' and gets an email' : ''}.`
		: `${people} people lose their place${told ? ' and get an email' : ''}.`;
	// Cancelling ends the claimed places and keeps the one assigned person.
	const claimed = item.claims.length;
	const reopen = claimed === 0 ? '' : claimed === people ? ' Opening it again does not bring them back.' : ' Opening it again brings back only the assigned person.';
	return `${question} ${lose}${reopen}`;
}

/** Says how many people are told that the item moves to these times. */
export function movedStaffingNote(item: Pick<EventStaffingItemDTO, 'status' | 'startsAt' | 'endsAt' | 'filledCount'>, startsAt: string | null, endsAt: string | null, now = Date.now()) {
	if (startsAt === (item.startsAt ?? null) && endsAt === (item.endsAt ?? null)) return null;
	// The server tells nobody about an item that is over, or that starts in the past.
	if (item.filledCount === 0 || item.status === 'completed' || item.status === 'cancelled' || (startsAt && Date.parse(startsAt) <= now)) return null;
	return item.filledCount === 1 ? 'The person on it gets an email about the new time.' : `The ${item.filledCount} people on it get an email about the new time.`;
}

/** What an item becomes when somebody opens it again. */
export function reopenedStaffingStatus(item: Pick<EventStaffingItemDTO, 'capacity' | 'filledCount'>): EventStaffingItemDTO['status'] {
	return item.filledCount >= item.capacity ? 'assigned' : 'open';
}

export function staffingKindLabel(kind: EventStaffingItemDTO['kind']) {
	return kind === 'task' ? 'Task' : 'Shift';
}

export function staffingWindowLabel(item: EventStaffingItemDTO, timeZone: string | null) {
	if (item.startsAt && item.endsAt) {
		return `${formatShowTime(item.startsAt, timeZone)} → ${formatShowTime(item.endsAt, timeZone)}`;
	}

	if (item.startsAt) {
		return `Starts ${formatShowTime(item.startsAt, timeZone)}`;
	}

	if (item.endsAt) {
		return `Ends ${formatShowTime(item.endsAt, timeZone)}`;
	}

	return 'No time window set';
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
