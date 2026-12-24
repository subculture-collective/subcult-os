import type { ContactDTO, CurrentUserDTO, CurrentWorkspaceDTO, PaymentAccountDTO, WorkspaceArchiveSummaryDTO, WorkspaceRole } from '../domain';
import { fakeApi, refuse } from './dom';
import { closedEvent, commitment, reminder, template, workspace } from './eventEditorApi';

export const contact: ContactDTO = {
  id: 'contact-1', workspaceId: 'workspace-1', displayName: 'Mira Door', email: 'mira@example.com', phone: '+15555550123',
  notes: 'Prefers late load-in', tags: ['door', 'trusted'], createdAt: '2026-06-13T20:00:00Z', updatedAt: '2026-06-13T20:10:00Z',
};
export const archiveSummary: WorkspaceArchiveSummaryDTO = {
  id: 'archive-1', eventId: 'event-1', title: 'Night Market', startsAt: closedEvent.startsAt, timeZone: null, locationDisplay: 'The Hall', noteCount: 1,
  reportId: 'report-1', settlementId: 'settlement-1', createdAt: '2026-06-14T03:00:00Z', updatedAt: '2026-06-14T03:10:00Z',
};

/** A server that cannot connect Stripe accounts, as most are. */
export const noPaymentAccount: PaymentAccountDTO = { available: false, status: 'none', accountId: null, country: null, checkedAt: null, countryFixed: false, salesStopped: false };

export function user(role: WorkspaceRole): CurrentUserDTO {
  return {
    id: 'person-1', email: 'viewer@example.com', displayName: 'Viewer',
    workspaces: [{ id: 'workspace-1', name: 'Main Room', role }, { id: 'workspace-2', name: 'Back Room', role: 'crew' }],
    invitations: [],
  };
}

/** A server holding one workspace with something in every coordinator panel. Others get only commitments they own: none here. */
export function workspaceApi(viewer: WorkspaceRole, replies: Record<string, unknown> = {}) {
  const coordinator = viewer === 'owner' || viewer === 'organizer';
  const shown: CurrentWorkspaceDTO = coordinator ? workspace(viewer) : { ...workspace(viewer), members: [] };
  const forCoordinators = (reply: unknown) => coordinator ? reply : refuse(403, 'forbidden');
  return fakeApi({
    'GET /api/me': user(viewer),
    'GET /api/workspaces/workspace-1': shown,
    'GET /api/workspaces/current': shown,
    'GET /api/workspaces/workspace-1/events': [closedEvent],
    'GET /api/workspaces/workspace-1/archives': forCoordinators([archiveSummary]),
    'GET /api/workspaces/workspace-1/contacts': forCoordinators([contact]),
    'GET /api/workspaces/workspace-1/commitments': coordinator ? [commitment] : [],
    'GET /api/workspaces/workspace-1/event-templates': forCoordinators([template]),
    'GET /api/workspaces/workspace-1/reminders': forCoordinators([reminder]),
    'GET /api/workspaces/workspace-1/payment-account': viewer === 'owner' || viewer === 'finance' ? noPaymentAccount : refuse(403, 'forbidden'),
    ...replies,
  });
}
