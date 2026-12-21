import { ApiError, api } from '../../api';
import type {
	CommitmentDTO,
	ContactDTO,
	CurrentUserDTO,
	CurrentWorkspaceDTO,
	DevEmailOutboxMessageDTO,
	EventTemplateDTO,
	EventDTO,
	ReminderEventDTO,
	WorkspaceArchiveSummaryDTO,
} from '../../domain';
import { normalizeCurrentWorkspace } from './workspaceModel';

type CurrentWorkspaceResponse = Omit<CurrentWorkspaceDTO, 'members' | 'invitations'> & {
	members?: CurrentWorkspaceDTO['members'] | null;
	invitations?: CurrentWorkspaceDTO['invitations'] | null;
};

export async function loadCurrentWorkspace() {
	try {
		return await api<CurrentWorkspaceResponse>('/api/workspaces/current');
	} catch (caught) {
		if (caught instanceof ApiError && caught.status === 404) return null;
		throw caught;
	}
}

export async function loadWorkspaceById(workspaceID: string) {
	return normalizeCurrentWorkspace(await api<CurrentWorkspaceResponse>(`/api/workspaces/${workspaceID}`));
}

export async function loadWorkspaceFallback(user: CurrentUserDTO) {
	const currentWorkspace = await loadCurrentWorkspace();
	if (currentWorkspace) {
		return { workspace: normalizeCurrentWorkspace(currentWorkspace), source: 'current' as const };
	}

	const fallback = user.workspaces[0];
	if (!fallback) {
		return null;
	}

	return {
		workspace: await loadWorkspaceById(fallback.id),
		source: 'default' as const,
	};
}

export async function selectWorkspace(user: CurrentUserDTO, requestedID: string | null) {
	if (requestedID) {
		try {
			return { workspace: await loadWorkspaceById(requestedID), notice: null };
		} catch (caught) {
			if (!(caught instanceof ApiError) || ![403, 404].includes(caught.status)) throw caught;
		}
	}
	const fallback = await loadWorkspaceFallback(user);
	if (!fallback) return null;
	return {
		workspace: fallback.workspace,
		notice: requestedID ? 'That Workspace is not available. Showing an accessible Workspace instead.' : null,
	};
}

export async function loadWorkspaceOverview(workspaceID: string, query: string) {
	const [events, archives] = await Promise.all([
		api<EventDTO[]>(`/api/workspaces/${workspaceID}/events`),
		loadWorkspaceArchives(workspaceID, query),
	]);
	return { events, archives };
}

export async function loadWorkspaceArchives(workspaceID: string, query: string) {
	const path = query ? `/api/workspaces/${workspaceID}/archives?q=${encodeURIComponent(query)}` : `/api/workspaces/${workspaceID}/archives`;
	try {
		return await api<WorkspaceArchiveSummaryDTO[]>(path);
	} catch (caught) {
		// Archives are coordinator-only; crew, door and finance get none.
		if (caught instanceof ApiError && caught.status === 403) return [];
		throw caught;
	}
}

export function loadWorkspaceContacts(workspaceID: string) {
	return api<ContactDTO[]>(`/api/workspaces/${workspaceID}/contacts`);
}

/** Crew, door and finance get only the commitments they own. */
export function loadWorkspaceCommitments(workspaceID: string) {
	return api<CommitmentDTO[]>(`/api/workspaces/${workspaceID}/commitments`);
}

export function loadWorkspaceTemplates(workspaceID: string) {
	return api<EventTemplateDTO[]>(`/api/workspaces/${workspaceID}/event-templates`);
}

export async function loadWorkspaceReminders(workspaceID: string) {
	return api<ReminderEventDTO[]>(`/api/workspaces/${workspaceID}/reminders`);
}

export async function loadDevEmailOutbox() {
	try {
		const response = await fetch('/api/dev/email-outbox', { credentials: 'include' });

		if (response.status === 401 || response.status === 404 || !response.ok) {
			return null;
		}

		const data = await response.json().catch(() => null);
		if (!Array.isArray(data)) {
			return null;
		}

		return data as DevEmailOutboxMessageDTO[];
	} catch {
		return null;
	}
}
