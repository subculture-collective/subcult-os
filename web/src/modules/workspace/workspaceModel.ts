import type { CurrentWorkspaceDTO, CommitmentDTO, ContactDTO, EventDTO, EventStatus, EventTemplateDTO, InvitationDTO, MemberDTO, WorkspaceArchiveSummaryDTO } from '../../domain';
import { showPhase } from '../showTime/showTime';

type CurrentWorkspaceResponse = Omit<CurrentWorkspaceDTO, 'members' | 'invitations'> & {
	members?: MemberDTO[] | null;
	invitations?: InvitationDTO[] | null;
};

export type TemplateFormState = {
	name: string;
	title: string;
	publicDescription: string;
	locationDisplay: string;
	ticketAllocation: string;
	pricingMode: 'free' | 'fixed';
	ticketPriceDollars: string;
	privateNotes: string;
};

export function normalizeCurrentWorkspace(workspace: CurrentWorkspaceResponse): CurrentWorkspaceDTO {
	return {
		...workspace,
		members: workspace.members ?? [],
		invitations: workspace.invitations ?? [],
	};
}

export function getRequestedWorkspaceId() {
	if (typeof window === 'undefined') {
		return null;
	}

	return new URLSearchParams(window.location.search).get('workspaceId');
}

export function getRequestedArchiveQuery() {
	if (typeof window === 'undefined') {
		return '';
	}

	return new URLSearchParams(window.location.search).get('q') ?? '';
}

export function emptyContactForm() {
	return { displayName: '', email: '', phone: '', tags: '', notes: '' };
}

export function contactFormFrom(contact: ContactDTO) {
	return {
		displayName: contact.displayName,
		email: contact.email ?? '',
		phone: contact.phone ?? '',
		tags: contact.tags.join(', '),
		notes: contact.notes,
	};
}

/** Splits comma-separated tags, dropping blanks and repeats whatever their case. */
export function parseTagList(value: string) {
	const tags = new Map<string, string>();
	for (const tag of value.split(',')) {
		const trimmed = tag.trim();
		if (trimmed && !tags.has(trimmed.toLowerCase())) tags.set(trimmed.toLowerCase(), trimmed);
	}
	return [...tags.values()];
}

export function emptyCommitmentForm() {
	return { title: '', description: '', dueAt: '', eventId: '' };
}

export function emptyTemplateForm(): TemplateFormState {
	return {
		name: '',
		title: '',
		publicDescription: '',
		locationDisplay: '',
		ticketAllocation: '',
		pricingMode: 'free',
		ticketPriceDollars: '0.00',
		privateNotes: '',
	};
}

export function templateFormFrom(template: EventTemplateDTO) {
	return {
		name: template.name,
		title: template.title,
		publicDescription: template.publicDescription,
		locationDisplay: template.locationDisplay,
		ticketAllocation: String(template.ticketAllocation),
		pricingMode: template.pricingMode,
		ticketPriceDollars: template.pricingMode === 'fixed' ? (template.ticketPriceCents / 100).toFixed(2) : '0.00',
		privateNotes: template.privateNotes,
	};
}

export function sortTemplates(templates: EventTemplateDTO[]) {
	return [...templates].sort((left, right) => left.name.localeCompare(right.name) || new Date(left.createdAt).getTime() - new Date(right.createdAt).getTime());
}

export function templatePricingLabel(template: EventTemplateDTO) {
	if (template.pricingMode === 'free') {
		return 'Free reservation';
	}

	const currency = template.ticketCurrency.toUpperCase() || 'USD';
	return `${new Intl.NumberFormat([], { style: 'currency', currency }).format(template.ticketPriceCents / 100)} ${currency}`;
}

export function sortContacts(contacts: ContactDTO[]) {
	return [...contacts].sort((left, right) => left.displayName.localeCompare(right.displayName) || new Date(left.createdAt).getTime() - new Date(right.createdAt).getTime());
}

export function sortCommitments(commitments: CommitmentDTO[]) {
	const statusOrder: Record<CommitmentDTO['status'], number> = { open: 0, done: 1, cancelled: 2 };

	return [...commitments].sort((left, right) => {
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

export function eventCountLabel(event: EventDTO) {
	return `Reserved ${event.reservedCount} / Checked in ${event.checkedInCount}`;
}

export function eventStatusLabel(status: EventStatus) {
	switch (status) {
		case 'draft':
			return 'Draft';
		case 'published':
			return 'Live';
		case 'postponed':
			return 'Postponed';
		case 'cancelled':
			return 'Cancelled';
		case 'end_of_night':
			return 'Closed';
	}
}

export function eventStatusTone(status: EventStatus) {
	switch (status) {
		case 'draft':
			return 'border-status-warning/25 bg-status-surface-warning text-status-warning';
		case 'published':
			return 'border-status-success/25 bg-status-surface-success text-status-success';
		case 'postponed':
			return 'border-status-warning/25 bg-status-surface-warning text-status-warning';
		case 'cancelled':
			return 'border-status-danger/25 bg-status-surface-danger text-status-danger';
		case 'end_of_night':
			return 'border-status-info/25 bg-status-surface-info text-status-info';
	}
}

export function eventStatusSurface(status: EventStatus) {
	switch (status) {
		case 'draft':
			return 'border-status-warning/20 bg-status-surface-warning';
		case 'published':
			return 'border-status-success/20 bg-status-surface-success';
		case 'postponed':
			return 'border-status-warning/20 bg-status-surface-warning';
		case 'cancelled':
			return 'border-status-danger/20 bg-status-surface-danger';
		case 'end_of_night':
			return 'border-status-info/20 bg-status-surface-info';
	}
}

// Where the event stands, and what comes next. Only an owner can do the second.
const statusSummaries = {
	draft: ['Draft. Not public yet.', 'Publish it when it is ready.'],
	before: ['Published. Guests can get tickets.', ''],
	on: ['On now.', 'Run End of Night when the room clears.'],
	over: ['The show is over. Tickets are no longer on sale.', 'Run End of Night to close it.'],
	postponed: ['Postponed. It has no new date yet.', 'Set one, or cancel the show.'],
	cancelled: ['Cancelled.', 'Refund guests, then close the event.'],
	end_of_night: ['Closed out. The report is ready.', ''],
};

export function eventStatusSummary(event: Pick<EventDTO, 'status' | 'startsAt' | 'endsAt'>, owner: boolean, now = Date.now()) {
	const [stands, next] = statusSummaries[event.status === 'published' ? showPhase(event, now) : event.status];
	return owner && next ? `${stands} ${next}` : stands;
}

export function staffingStatusCopy(event: EventDTO) {
	const staffingTotal = event.staffingOpenCount + event.staffingAssignedCount + event.staffingCompletedCount + event.staffingCancelledCount;
	const unresolvedCount = event.staffingOpenCount + event.staffingAssignedCount;

	if (staffingTotal === 0) {
		return 'No staffing items yet.';
	}

	if (unresolvedCount > 0) {
		return 'Unresolved staffing remains before closeout.';
	}

	return 'All staffing complete.';
}

export function archiveLearningLoopCopy(archives: WorkspaceArchiveSummaryDTO[]) {
	const hasArchives = archives.length > 0;
	const hasNotes = archives.some((archive) => archive.noteCount > 0);
	const hasSeededDraft = archives.some((archive) => Boolean(archive.seededEventId));

	if (!hasArchives) {
		return 'Closed events are archived here, private to the workspace.';
	}

	if (!hasNotes) {
		return 'Open an archive and write down the first lesson.';
	}

	if (!hasSeededDraft) {
		return 'Use lessons to seed the next draft.';
	}

	return 'Review the seeded draft before publishing.';
}
