import type {
  CommitmentDTO, CurrentWorkspaceDTO, EventArchiveDTO, EventDTO, EventEmailsDTO, EventInputListDTO, EventParticipantDTO, EventReportDTO, EventRoleApplicationDTO,
  EventRoleDTO, EventSettlementDTO, EventStaffingItemDTO, EventTemplateDTO, NotificationEventDTO, ReminderEventDTO, WorkspaceRole,
} from '../domain';
import { fakeApi } from './dom';

export const event: EventDTO = {
  id: 'event-1', workspaceId: 'workspace-1', title: 'Night Market', startsAt: '2026-06-13T23:00:00Z', timeZone: null, endsAt: null,
  publicDescription: 'A late set.', locationDisplay: 'The Hall', imageUrl: null, canUploadImage: false, ticketAllocation: 100, pricingMode: 'fixed',
  ticketPriceCents: 1800, ticketCurrency: 'usd', refundNote: '', refundPolicy: 'The refund rules.', reservedCount: 0, checkedInCount: 0, staffingOpenCount: 0, staffingAssignedCount: 0,
  staffingCompletedCount: 0, staffingCancelledCount: 0, status: 'draft', publicSlug: null, cancelledAt: null, publicUrl: null, hiddenReason: null,
};
export const publishedEvent: EventDTO = { ...event, status: 'published', publicSlug: 'night-market', publicUrl: '/e/night-market' };
export const postponedEvent: EventDTO = { ...publishedEvent, status: 'postponed', reservedCount: 26 };
export const cancelledEvent: EventDTO = { ...publishedEvent, status: 'cancelled', cancelledAt: '2026-06-12T18:00:00Z', reservedCount: 26 };
export const closedEvent: EventDTO = { ...publishedEvent, status: 'end_of_night', reservedCount: 26, checkedInCount: 20 };

const unsent = { toSend: 0, waiting: 0, held: 0, sent: 0, failed: [] };
const cancellationMessage = { ...unsent, subject: 'Cancelled: Night Market' };
export const cancellationEmail: EventEmailsDTO = {
  guests: { ...cancellationMessage, body: 'Night Market is cancelled.\n\nView your ticket: [link to their ticket]', toSend: 26 },
  crew: { ...cancellationMessage, body: 'Night Market is cancelled. You are no longer needed for it.', toSend: 1 },
};
const postponementMessage = { ...unsent, subject: 'Postponed: Night Market' };
export const postponementEmail: EventEmailsDTO = {
  guests: { ...postponementMessage, body: 'Night Market is postponed. Your ticket stays valid for the new date.', toSend: 26 },
  crew: { ...postponementMessage, body: 'Night Market is postponed. You are not needed on that date.', toSend: 1 },
};
const moveMessage = { ...unsent, subject: 'New date and time: Night Market' };
/** The emails about a move that nobody needs to hear of. */
export const moveEmail: EventEmailsDTO = { guests: { ...moveMessage, body: 'Night Market has moved. Your ticket is still valid.' }, crew: { ...moveMessage, body: 'Night Market has moved. Check the times of your shifts.' } };
export function eventEmailPath(about: 'cancellation' | 'postponement' | 'move') {
  return `/api/events/event-1/${about}-email?timeZone=${encodeURIComponent(Intl.DateTimeFormat().resolvedOptions().timeZone)}`;
}

export function workspace(role: WorkspaceRole): CurrentWorkspaceDTO {
  return {
    id: 'workspace-1', name: 'Main Room', role, invitations: [], blockedReason: null,
    members: [{ personId: 'person-2', id: 'member-1', email: 'morgan@example.com', displayName: 'Morgan', role: 'member', accessState: 'active' }],
  };
}

export const role: EventRoleDTO = {
  id: 'role-1', eventId: 'event-1', name: 'Performer', description: 'Play a 20-minute set.', capacity: 3, public: true, active: true,
  createdAt: '2026-06-13T20:00:00Z', updatedAt: '2026-06-13T20:00:00Z',
};
export const application: EventRoleApplicationDTO = {
  id: 'application-1', eventId: 'event-1', roleId: 'role-1', applicantName: 'Alex', applicantEmail: 'alex@example.com',
  message: 'Bring a keyboard.', status: 'submitted', accountLinked: false, access: 'none', createdAt: '2026-06-13T21:00:00Z', updatedAt: '2026-06-13T21:00:00Z',
};
export const participant: EventParticipantDTO = {
  applicationId: 'application-1', roleId: 'role-1', roleName: 'Performer', applicantName: 'Alex', applicantEmail: 'alex@example.com',
  status: 'confirmed', updatedAt: '2026-06-13T22:00:00Z',
};
export const staffingItem: EventStaffingItemDTO = {
  id: 'staffing-1', eventId: 'event-1', title: 'Load in', kind: 'task', notes: 'Bring the banner.', participantRequirements: '',
  startsAt: '2026-06-13T21:00:00Z', endsAt: '2026-06-13T21:30:00Z', assignedPersonId: 'person-2', assigneeName: 'Morgan', status: 'assigned',
  createdAt: '2026-06-13T20:00:00Z', updatedAt: '2026-06-13T20:10:00Z', capacity: 1, claimsOpen: false, releaseCutoffHours: 0,
  claimRoleIds: [], filledCount: 1, claims: [],
};
export const commitment: CommitmentDTO = {
  id: 'commitment-1', workspaceId: 'workspace-1', eventId: 'event-1', title: 'Confirm projector', description: 'Keep private',
  dueAt: '2026-06-14T18:00:00Z', status: 'open', ownerPersonId: 'person-2', createdByPersonId: 'person-1',
  createdAt: '2026-06-13T20:15:00Z', updatedAt: '2026-06-13T20:15:00Z',
};
export const template: EventTemplateDTO = {
  id: 'template-1', workspaceId: 'workspace-1', name: 'Monthly Market', title: 'Night Market', publicDescription: 'Public copy',
  locationDisplay: 'The Hall', ticketAllocation: 40, pricingMode: 'fixed', ticketPriceCents: 1500, ticketCurrency: 'usd',
  privateNotes: 'Template private notes', createdAt: '2026-06-13T19:00:00Z', updatedAt: '2026-06-13T19:05:00Z',
};
export const notification: NotificationEventDTO = {
  id: 'notification-1', eventId: 'event-1', recipientEmail: 'alex@example.com', notificationType: 'role_application.accepted',
  relatedType: 'role_application', relatedId: 'application-1', subject: 'Application accepted for Performer',
  preview: 'Application accepted for Performer', status: 'queued', createdAt: '2026-06-13T22:30:00Z',
};
export const reminder: ReminderEventDTO = {
  id: 'reminder-1', workspaceId: 'workspace-1', eventId: 'event-1', sourceType: 'commitment', sourceId: 'commitment-1',
  reminderType: 'commitment.due', recipientEmail: 'morgan@example.com', dueAt: '2026-06-14T18:00:00Z', status: 'queued',
  subject: 'Reminder subject', preview: 'Reminder preview', createdAt: '2026-06-13T22:40:00Z',
};
export const report: EventReportDTO = {
  id: 'report-1', eventId: 'event-1', title: 'End of night report', startsAt: event.startsAt, publicUrl: '/e/night-market',
  ticketAllocation: 100, ticketsReserved: 26, ticketsCheckedIn: 20, noShows: 6,
  settlementSummary: { currency: 'usd', grossPaidRevenueCents: 3000, paidTicketCount: 12, pendingTicketCount: 3, cancelledTicketCount: 4, freeTicketCount: 5, reservedCount: 24 },
  generatedAt: '2026-06-14T03:00:00Z', generatedByMemberEmail: 'operator@example.com',
};
export const settlement: EventSettlementDTO = {
  id: 'settlement-1', eventId: 'event-1', currency: 'usd', grossPaidRevenueCents: 3000, paidTicketCount: 12, pendingTicketCount: 3,
  cancelledTicketCount: 4, freeTicketCount: 5, reservedCount: 24, adjustmentTotalCents: -250, netTotalCents: 2750, status: 'open',
  generatedAt: '2026-06-14T03:00:00Z',
  finalizedByName: null,
  adjustments: [{ id: 'adjustment-1', settlementId: 'settlement-1', amountCents: -250, label: 'Cash drawer', reason: 'Counted short at closeout', createdByPersonId: 'person-2', createdByName: 'Mina', createdAt: '2026-06-14T03:15:00Z' }],
};
export const archive: EventArchiveDTO = {
  id: 'archive-1', eventId: 'event-1', reportId: 'report-1', settlementId: 'settlement-1', status: 'private', noteCount: 1,
  participants: [{ id: 'archive-participant-1', archiveId: 'archive-1', sourceApplicationId: 'application-1', roleName: 'Performer', participantName: 'Blair', status: 'accepted', createdAt: '2026-06-14T03:05:00Z' }],
  staffingItems: [{ id: 'archive-staffing-1', archiveId: 'archive-1', sourceStaffingItemId: 'staffing-1', title: 'Door shift', kind: 'shift', status: 'open', assigneeName: 'Morgan', createdAt: '2026-06-14T03:05:00Z' }],
  notes: [{ id: 'note-1', archiveId: 'archive-1', body: 'Move doors earlier.', createdByPersonId: 'person-2', createdAt: '2026-06-14T03:10:00Z' }],
  createdAt: '2026-06-14T03:00:00Z', updatedAt: '2026-06-14T03:10:00Z',
};
const inputList: EventInputListDTO = { eventId: 'event-1', eventTitle: 'Night Market', canEdit: true, orderVersion: 0, acts: [], channels: [] };

/** A server holding one event with something in every panel. */
export function eventEditorApi(shown: EventDTO, viewer: WorkspaceRole, replies: Record<string, unknown> = {}) {
  const closed = shown.status === 'end_of_night';
  return fakeApi({
    'GET /api/events/event-1': shown,
    'GET /api/workspaces/workspace-1': workspace(viewer),
    'GET /api/events/event-1/roles': [role],
    'GET /api/events/event-1/role-applications': [application],
    'GET /api/events/event-1/participants': [participant],
    'GET /api/events/event-1/staffing': [staffingItem],
    'GET /api/events/event-1/commitments': [commitment],
    'GET /api/events/event-1/notifications': [notification],
    'GET /api/events/event-1/reminders': [reminder],
    'GET /api/workspaces/workspace-1/event-templates': [template],
    'GET /api/events/event-1/finance-lines': [],
    'GET /api/events/event-1/payment-problems': [],
    'GET /api/events/event-1/paid-tickets': [],
    'GET /api/events/event-1/free-tickets': [],
    'GET /api/events/event-1/polls': [],
    'GET /api/events/event-1/occurrences': [],
    'GET /api/events/event-1/input-list': inputList,
    'GET /api/workspaces/workspace-1/profiles': [],
    'GET /api/workspaces/workspace-1/events': [shown],
    [`GET ${eventEmailPath('cancellation')}`]: cancellationEmail,
    [`GET ${eventEmailPath('postponement')}`]: postponementEmail,
    [`GET ${eventEmailPath('move')}`]: moveEmail,
    ...(closed ? {
      'GET /api/events/event-1/report': report,
      'GET /api/events/event-1/settlement': settlement,
      'GET /api/events/event-1/archive': archive,
    } : {}),
    ...replies,
  });
}
