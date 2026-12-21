// Response types come from Go; see api-types.gen.ts. Request types and names for
// parts of a response are kept here.
import type {
  AccessInformationRevisionDTO,
  AccessWorksheetDTO,
  AnnouncementDTO,
  AnnouncementPreviewDTO,
  BacklinePreviewDTO,
  ChannelHandoffDTO,
  EventDTO,
  KorkReceiverPolicy,
  LifecycleIntentActionDTO,
  WorkspaceDTO,
} from './api-types.gen';

export type * from './api-types.gen';

export type WorkspaceRole = WorkspaceDTO['role'];

export type EventStatus = EventDTO['status'];

export interface CreateContactRequestDTO {
  displayName: string;
  email?: string;
  phone?: string;
  notes?: string;
  tags?: string[];
}

export interface UpdateContactRequestDTO {
  displayName?: string | null;
  email?: string | null;
  phone?: string | null;
  notes?: string | null;
  tags?: string[];
  clearEmail?: boolean;
  clearPhone?: boolean;
}

export interface CreateEventTemplateRequestDTO {
  name: string;
  title: string;
  publicDescription?: string;
  locationDisplay?: string;
  ticketAllocation?: number;
  pricingMode?: string;
  ticketPriceCents?: number;
  ticketCurrency?: string;
  privateNotes?: string;
}

export interface UpdateEventTemplateRequestDTO {
  name?: string | null;
  title?: string | null;
  publicDescription?: string | null;
  locationDisplay?: string | null;
  ticketAllocation?: number | null;
  pricingMode?: string | null;
  ticketPriceCents?: number | null;
  ticketCurrency?: string | null;
  privateNotes?: string | null;
}

export interface ApplyEventTemplateRequestDTO {
  templateId: string;
}

export interface CreateCommitmentRequestDTO {
  title: string;
  description?: string;
  dueAt?: string;
  eventId?: string;
  contactId?: string;
  ownerPersonId?: string;
}

export interface UpdateCommitmentRequestDTO {
  title?: string | null;
  description?: string | null;
  dueAt?: string | null;
  eventId?: string | null;
  contactId?: string | null;
  ownerPersonId?: string | null;
  status?: 'open' | 'done' | 'cancelled' | null;
  clearDueAt?: boolean;
  clearEvent?: boolean;
  clearContact?: boolean;
  clearOwner?: boolean;
}

export type LifecycleActionKind = LifecycleIntentActionDTO['actionKind'];

export interface CreateEventStaffingRequestDTO {
  title: string;
  kind: 'task' | 'shift';
  notes: string;
  participantRequirements?: string;
  startsAt?: string | null;
  endsAt?: string | null;
}

export interface UpdateEventStaffingRequestDTO {
  title?: string | null;
  notes?: string | null;
  participantRequirements?: string | null;
  startsAt?: string | null;
  clearStartsAt?: boolean;
  endsAt?: string | null;
  clearEndsAt?: boolean;
  assignedPersonId?: string | null;
  assignedApplicationId?: string | null;
  clearAssignee?: boolean;
  status?: 'open' | 'assigned' | 'completed' | 'cancelled' | null;
}

export type EventAccessTopic = AccessInformationRevisionDTO['topic'];
// The server uses one shape for events and venues. These name the fields each
// one always has.
export type EventAccessWorksheetDTO = AccessWorksheetDTO & { eventId: string };
export type VenueAccessWorksheetDTO = AccessWorksheetDTO & { placeId: string; placeName: string };

export type AnnouncementStatus = AnnouncementDTO['status'];
export type ChannelHandoffStatus = ChannelHandoffDTO['status'];
export type AnnouncementDeliveryPath = AnnouncementPreviewDTO['deliveryPath'];
export interface ListmonkBindingInput {
  label: string;
  listId: number;
  templateId: number;
  senderAddress: string;
  disclosureVersion: string;
  korkPolicy?: KorkReceiverPolicy;
}
export type BacklineHandoffBlocker = BacklinePreviewDTO['blockers'][number];
