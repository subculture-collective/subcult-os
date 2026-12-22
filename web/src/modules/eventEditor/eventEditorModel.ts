import { centsFromDecimal, signedCentsFromDecimal } from '../financeLines/financeLineModel';
import type {
	MemberDTO,
	CommitmentDTO,
	EventDTO,
	EventRoleApplicationDTO,
	EventRoleDTO,
	EventStaffingItemDTO,
	EventTemplateDTO,
} from '../../domain';
import { sortRunOfShowItems } from '../runOfShow/runOfShowModel';

export type FormState = {
	title: string;
	startsAt: string;
	startsAtSource?: string;
	endsAt?: string;
	endsAtSource?: string;
	publicDescription: string;
	locationDisplay: string;
	ticketAllocation: string;
	pricingMode: 'free' | 'fixed';
	ticketPriceDollars: string;
	refundNote: string;
};

export type SettlementAdjustmentFormState = {
	amountDollars: string;
	label: string;
	reason: string;
};

export type CommitmentFormState = {
	title: string;
	description: string;
	dueAt: string;
};

export const applicationReviewStatusOptions: { value: EventRoleApplicationDTO['status']; label: string }[] = [
	{ value: 'submitted', label: 'Submitted' },
	{ value: 'under_review', label: 'Under review' },
	{ value: 'accepted', label: 'Accepted' },
	{ value: 'waitlisted', label: 'Waitlisted' },
	{ value: 'rejected', label: 'Rejected' },
	{ value: 'withdrawn', label: 'Withdrawn' },
	{ value: 'confirmed', label: 'Confirmed' },
];

export function isNewEvent(eventId: string) {
	return eventId === '' || eventId === 'new';
}

export function getWorkspaceId() {
	if (typeof window === 'undefined') {
		return '';
	}

	return new URLSearchParams(window.location.search).get('workspaceId') ?? '';
}

export function toInputValue(value: string) {
	const date = new Date(value);
	if (Number.isNaN(date.getTime())) {
		return '';
	}

	const offset = date.getTimezoneOffset();
	return new Date(date.getTime() - offset * 60_000).toISOString().slice(0, 16);
}

export function fromInputValue(value: string) {
	return new Date(value).toISOString();
}

export function toRfc3339DateTime(value: string) {
	if (!value) {
		return undefined;
	}

	const date = new Date(value);
	return Number.isNaN(date.getTime()) ? undefined : date.toISOString();
}

export function emptyForm(): FormState {
	return {
		title: '',
		startsAt: '',
		publicDescription: '',
		locationDisplay: '',
		ticketAllocation: '1',
		pricingMode: 'free',
		ticketPriceDollars: '0.00',
		refundNote: '',
	};
}

export function formFromEvent(event: EventDTO): FormState {
	return {
		title: event.title,
		startsAt: toInputValue(event.startsAt),
		startsAtSource: event.startsAt,
		...(event.endsAt !== undefined ? { endsAt: event.endsAt ? toInputValue(event.endsAt) : '', endsAtSource: event.endsAt ?? undefined } : {}),
		publicDescription: event.publicDescription,
		locationDisplay: event.locationDisplay,
		ticketAllocation: String(event.ticketAllocation),
		pricingMode: event.pricingMode,
		ticketPriceDollars: (event.ticketPriceCents / 100).toFixed(2),
		refundNote: event.refundNote ?? '',
	};
}

export function formsMatch(left: FormState, right: FormState) {
	return (
		left.title === right.title &&
		left.startsAt === right.startsAt &&
		(left.endsAt ?? '') === (right.endsAt ?? '') &&
		left.publicDescription === right.publicDescription &&
		left.locationDisplay === right.locationDisplay &&
		left.ticketAllocation === right.ticketAllocation &&
		left.pricingMode === right.pricingMode &&
		left.ticketPriceDollars === right.ticketPriceDollars &&
		left.refundNote === right.refundNote
	);
}

export function formatMoney(cents: number, currency: string) {
	const normalizedCurrency = currency.trim().toUpperCase() || 'USD';
	return `${new Intl.NumberFormat([], { style: 'currency', currency: normalizedCurrency }).format(cents / 100)} ${normalizedCurrency}`;
}

export function formatSignedMoney(cents: number, currency: string) {
	const sign = cents < 0 ? '-' : '+';
	return `${sign}${formatMoney(Math.abs(cents), currency)}`;
}

const minimumTicketPriceCents = 50;

export function ticketPriceError(value: string) {
	const cents = centsFromDecimal(value);
	if (cents === null) return 'Enter the ticket price as an amount, like 12.50.';
	return cents < minimumTicketPriceCents ? 'The ticket price must be at least $0.50.' : null;
}

export function ticketPriceInCents(form: { pricingMode: 'free' | 'fixed'; ticketPriceDollars: string }) {
	if (form.pricingMode !== 'fixed') return 0;
	const error = ticketPriceError(form.ticketPriceDollars);
	if (error) throw new Error(error);
	return centsFromDecimal(form.ticketPriceDollars) as number;
}

export function adjustmentAmountError(value: string) {
	const cents = signedCentsFromDecimal(value);
	if (cents === null) return 'Enter the adjustment as an amount, like 12.50 or -2.00.';
	return cents === 0 ? 'The adjustment cannot be zero.' : null;
}

export function settlementAdjustmentPayload(form: SettlementAdjustmentFormState) {
	const error = adjustmentAmountError(form.amountDollars);
	if (error) throw new Error(error);
	return {
		amountCents: signedCentsFromDecimal(form.amountDollars) as number,
		label: form.label.trim(),
		reason: form.reason.trim(),
	};
}

export function formatDateTime(value: string) {
	const date = new Date(value);
	return Number.isNaN(date.getTime()) ? value : new Intl.DateTimeFormat([], { dateStyle: 'medium', timeStyle: 'short' }).format(date);
}

export function emptySettlementAdjustmentForm(): SettlementAdjustmentFormState {
	return { amountDollars: '', label: '', reason: '' };
}

export function emptyCommitmentForm(): CommitmentFormState {
	return { title: '', description: '', dueAt: '' };
}

export function sortTemplates(templates: EventTemplateDTO[]) {
	return [...templates].sort(
		(left, right) => left.name.localeCompare(right.name) || new Date(left.createdAt).getTime() - new Date(right.createdAt).getTime(),
	);
}

export function sortCommitments(items: CommitmentDTO[]) {
	const statusOrder: Record<CommitmentDTO['status'], number> = { open: 0, done: 1, cancelled: 2 };

	return [...items].sort((left, right) => {
		const statusDelta = statusOrder[left.status] - statusOrder[right.status];
		if (statusDelta !== 0) return statusDelta;

		const leftDue = left.dueAt ? new Date(left.dueAt).getTime() : Number.POSITIVE_INFINITY;
		const rightDue = right.dueAt ? new Date(right.dueAt).getTime() : Number.POSITIVE_INFINITY;
		if (leftDue !== rightDue) return leftDue - rightDue;

		return new Date(left.createdAt).getTime() - new Date(right.createdAt).getTime();
	});
}

export function commitmentStatusLabel(status: CommitmentDTO['status']) {
	switch (status) {
		case 'open':
			return 'Open';
		case 'done':
			return 'Done';
		case 'cancelled':
			return 'Cancelled';
	}
}

export function commitmentStatusTone(status: CommitmentDTO['status']) {
	switch (status) {
		case 'open':
			return 'border-status-warning/20 bg-status-surface-warning text-status-warning';
		case 'done':
			return 'border-status-success/20 bg-status-surface-success text-status-success';
		case 'cancelled':
			return 'border-status-danger/20 bg-status-surface-danger text-status-danger';
	}
}

export function pricingSummary(event: EventDTO | null) {
	if (!event || event.pricingMode === 'free') {
		return 'Free reservation';
	}

	return formatMoney(event.ticketPriceCents, event.ticketCurrency);
}

export function reportEndOfNightCopy() {
	return 'This is the end-of-night snapshot for the event.';
}

export function settlementStatusLabel(status: 'open' | 'finalized') {
	return status === 'finalized' ? 'finalized (locked)' : 'open';
}

export function settlementLockedCopy(finalizedAt: string | null | undefined, finalizedByPersonId: string | null | undefined) {
	return `Finalized${finalizedAt ? ` on ${formatDateTime(finalizedAt)}` : ''}${finalizedByPersonId ? ` by ${finalizedByPersonId}` : ''}.`;
}

export function settlementAdjustmentsEmptyCopy() {
	return 'No adjustments yet.';
}

export function settlementAdjustmentsLockedCopy() {
	return 'Adjustments are locked after settlement finalization.';
}

export function buildPayload(form: FormState) {
	const source = form.startsAtSource;
	const hydratedInput = source ? toInputValue(source) : '';
	// Keep the exact server instant when the minute control is unchanged. This
	// also retains which offset was selected during a repeated local hour.
	const startsAt = source && hydratedInput && hydratedInput === form.startsAt ? source : fromInputValue(form.startsAt);
	return {
		title: form.title.trim(),
		startsAt,
		...(form.endsAt !== undefined ? { endsAt: form.endsAt ? (form.endsAtSource && toInputValue(form.endsAtSource) === form.endsAt ? form.endsAtSource : fromInputValue(form.endsAt)) : '' } : {}),
		publicDescription: form.publicDescription.trim(),
		locationDisplay: form.locationDisplay.trim(),
		ticketAllocation: Number(form.ticketAllocation),
		pricingMode: form.pricingMode,
		ticketPriceCents: ticketPriceInCents(form),
		ticketCurrency: 'usd',
		...(form.pricingMode === 'fixed' ? { refundNote: form.refundNote.trim() } : {}),
	};
}

export function buildRoleNameById(roles: EventRoleDTO[] | null) {
	return new Map<string, string>((roles ?? []).map((role) => [role.id, role.name] as [string, string]));
}

export function buildStaffingCounts(items: EventStaffingItemDTO[] | null) {
	return (items ?? []).reduce(
		(counts, item) => ({
			...counts,
			[item.status]: counts[item.status] + 1,
		}),
		{ open: 0, assigned: 0, completed: 0, cancelled: 0 },
	);
}

export function buildStaffingGroups(items: EventStaffingItemDTO[] | null): Array<{ kind: 'task' | 'shift'; label: string; items: EventStaffingItemDTO[] }> {
	const staffingItems = items ?? [];
	const staffingTasks = sortRunOfShowItems(staffingItems.filter((item) => item.kind === 'task'));
	const staffingShifts = sortRunOfShowItems(staffingItems.filter((item) => item.kind === 'shift'));

	return [
		{ kind: 'task', label: 'Tasks', items: staffingTasks },
		{ kind: 'shift', label: 'Shifts', items: staffingShifts },
	];
}

export function buildCommitmentCounts(items: CommitmentDTO[] | null) {
	return (items ?? []).reduce(
		(counts, commitment) => ({
			...counts,
			[commitment.status]: counts[commitment.status] + 1,
		}),
		{ open: 0, done: 0, cancelled: 0 },
	);
}

// Membership IDs authorize role management; staffing assignments use person IDs.
// Older API responses without person identity cannot safely offer assignments.
export function buildStaffingMemberOptions(members: MemberDTO[]) {
	return members.filter(member => member.accessState === 'active' && Boolean(member.personId?.trim()))
		.map(member => ({ value: `member:${member.personId}`, label: member.displayName ?? member.email }));
}
