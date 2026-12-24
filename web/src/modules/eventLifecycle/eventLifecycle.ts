import type { EventStatus } from '../../domain';

export const EVENT_STATUS_DRAFT = 'draft' as const;
export const EVENT_STATUS_PUBLISHED = 'published' as const;
export const EVENT_STATUS_POSTPONED = 'postponed' as const;
export const EVENT_STATUS_CANCELLED = 'cancelled' as const;
export const EVENT_STATUS_END_OF_NIGHT = 'end_of_night' as const;

export function isDraftEvent(status: EventStatus | null | undefined) {
	return status === EVENT_STATUS_DRAFT;
}

export function isPublishedEvent(status: EventStatus | null | undefined) {
	return status === EVENT_STATUS_PUBLISHED;
}

export function isPostponedEvent(status: EventStatus | null | undefined) {
	return status === EVENT_STATUS_POSTPONED;
}

export function isCancelledEvent(status: EventStatus | null | undefined) {
	return status === EVENT_STATUS_CANCELLED;
}

export function isClosedEvent(status: EventStatus | null | undefined) {
	return status === EVENT_STATUS_END_OF_NIGHT;
}

export function eventLifecycleLabel(status: EventStatus) {
	switch (status) {
		case EVENT_STATUS_DRAFT:
			return 'Draft';
		case EVENT_STATUS_PUBLISHED:
			return 'Published';
		case EVENT_STATUS_POSTPONED:
			return 'Postponed';
		case EVENT_STATUS_CANCELLED:
			return 'Cancelled';
		case EVENT_STATUS_END_OF_NIGHT:
			return 'End of Night';
	}
}

export function eventLifecycleTone(status: EventStatus) {
	switch (status) {
		case EVENT_STATUS_DRAFT:
			return 'border-status-warning/30 bg-status-surface-warning text-status-warning';
		case EVENT_STATUS_PUBLISHED:
			return 'border-status-success/30 bg-status-surface-success text-status-success';
		case EVENT_STATUS_POSTPONED:
			return 'border-status-warning/30 bg-status-surface-warning text-status-warning';
		case EVENT_STATUS_CANCELLED:
			return 'border-status-danger/30 bg-status-surface-danger text-status-danger';
		case EVENT_STATUS_END_OF_NIGHT:
			return 'border-status-info/30 bg-status-surface-info text-status-info';
	}
}

export function eventLifecycleSurface(status: EventStatus) {
	switch (status) {
		case EVENT_STATUS_DRAFT:
			return 'border-status-warning/20 bg-status-surface-warning';
		case EVENT_STATUS_PUBLISHED:
			return 'border-status-success/20 bg-status-surface-success';
		case EVENT_STATUS_POSTPONED:
			return 'border-status-warning/20 bg-status-surface-warning';
		case EVENT_STATUS_CANCELLED:
			return 'border-status-danger/20 bg-status-surface-danger';
		case EVENT_STATUS_END_OF_NIGHT:
			return 'border-status-info/20 bg-status-surface-info';
	}
}

export function eventLifecycleSummary(status: EventStatus) {
	switch (status) {
		case EVENT_STATUS_DRAFT:
			return 'Private until you publish. Work through the checklist first.';
		case EVENT_STATUS_PUBLISHED:
			return 'Live. The public page is up. Run End of Night when the door closes.';
		case EVENT_STATUS_POSTPONED:
			return 'Postponed. The public page says so. Set its new date, or cancel it.';
		case EVENT_STATUS_CANCELLED:
			return 'Cancelled. The public page says so. Refund guests, then close the event.';
		case EVENT_STATUS_END_OF_NIGHT:
			return 'Closed out. The report is on this page.';
	}
}
