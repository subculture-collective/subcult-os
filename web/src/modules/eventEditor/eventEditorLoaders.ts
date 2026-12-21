import { ApiError, api } from '../../api';
import type {
	CommitmentDTO,
	CurrentWorkspaceDTO,
	EventArchiveDTO,
	EventDTO,
	EventParticipantDTO,
	EventReportDTO,
	EventRoleApplicationDTO,
	EventRoleDTO,
	EventSettlementDTO,
	EventStaffingItemDTO,
	EventTemplateDTO,
	NotificationEventDTO,
	ReminderEventDTO,
} from '../../domain';
import { sortCommitments, sortTemplates } from './eventEditorModel';
import { sortRunOfShowItems } from '../runOfShow/runOfShowModel';

export type ApiClient = typeof api;

export type EventEditorFinancePanelLoadResult<T> = {
	data: T | null;
	denied: boolean;
};

export async function loadEventEditorEvent(apiClient: ApiClient, eventId: string) {
	return apiClient<EventDTO>(`/api/events/${eventId}`);
}

export async function loadEventEditorReport(apiClient: ApiClient, eventId: string): Promise<EventEditorFinancePanelLoadResult<EventReportDTO>> {
	try {
		return { data: await apiClient<EventReportDTO>(`/api/events/${eventId}/report`), denied: false };
	} catch (caught) {
		if (caught instanceof ApiError && caught.status === 404) return { data: null, denied: false };
		if (caught instanceof ApiError && caught.status === 403) return { data: null, denied: true };
		throw caught;
	}
}

export async function loadEventEditorArchive(apiClient: ApiClient, eventId: string) {
	try {
		return await apiClient<EventArchiveDTO>(`/api/events/${eventId}/archive`);
	} catch (caught) {
		// 404: no archive yet. 403: archives are coordinator-only.
		if (caught instanceof ApiError && (caught.status === 404 || caught.status === 403)) {
			return null;
		}

		throw caught;
	}
}

export async function loadEventEditorWorkspace(apiClient: ApiClient, workspaceId: string) {
	return apiClient<CurrentWorkspaceDTO>(`/api/workspaces/${workspaceId}`);
}

export async function loadEventEditorRoles(apiClient: ApiClient, eventId: string) {
	return apiClient<EventRoleDTO[]>(`/api/events/${eventId}/roles`);
}

export async function loadEventEditorApplications(apiClient: ApiClient, eventId: string) {
	return apiClient<EventRoleApplicationDTO[]>(`/api/events/${eventId}/role-applications`);
}

async function nullIfMissing<T>(request: Promise<T>) {
	try {
		return await request;
	} catch (caught) {
		if (caught instanceof ApiError && caught.status === 404) return null;
		throw caught;
	}
}

export async function loadEventEditorNotifications(apiClient: ApiClient, eventId: string) {
	return nullIfMissing(apiClient<NotificationEventDTO[]>(`/api/events/${eventId}/notifications`));
}

export async function loadEventEditorReminders(apiClient: ApiClient, eventId: string) {
	return nullIfMissing(apiClient<ReminderEventDTO[]>(`/api/events/${eventId}/reminders`));
}

export async function loadEventEditorParticipants(apiClient: ApiClient, eventId: string) {
	return apiClient<EventParticipantDTO[]>(`/api/events/${eventId}/participants`);
}

export async function loadEventEditorStaffing(apiClient: ApiClient, eventId: string) {
	return sortRunOfShowItems(await apiClient<EventStaffingItemDTO[]>(`/api/events/${eventId}/staffing`));
}

export async function loadEventEditorSettlement(apiClient: ApiClient, eventId: string) {
	return nullIfMissing(apiClient<EventSettlementDTO>(`/api/events/${eventId}/settlement`));
}

export async function loadEventEditorCommitments(apiClient: ApiClient, eventId: string) {
	return sortCommitments(await apiClient<CommitmentDTO[]>(`/api/events/${eventId}/commitments`));
}

export async function loadEventEditorTemplates(apiClient: ApiClient, workspaceId: string) {
	try {
		return sortTemplates(await apiClient<EventTemplateDTO[]>(`/api/workspaces/${workspaceId}/event-templates`));
	} catch (caught) {
		if (caught instanceof ApiError && caught.status === 403) {
			return null;
		}

		throw caught;
	}
}
