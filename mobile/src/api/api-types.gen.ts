// Generated from the Go response types by make api-types. Do not edit.

export interface ATProtoLinkDTO {
  did: string;
  handle: string | null;
  verifiedAt: string;
}

export interface ATProtoLinksDTO {
  links: ATProtoLinkDTO[];
}

export interface ATProtoStartDTO {
  authorizationUrl: string;
}

export interface AccessComparisonOccurrenceDTO {
  id: string;
  name: string;
  startsAt: string;
  status: 'scheduled' | 'rescheduled' | 'postponed' | 'cancelled';
  updatedAt: string;
  placeId?: string;
}

export interface AccessInformationRevisionDTO {
  evaluatedAt: string;
  id?: string;
  topic: 'entry' | 'bathrooms' | 'seating' | 'sensory' | 'transit' | 'contact';
  scope: 'event' | 'venue';
  revision: number;
  value: 'unknown' | 'yes' | 'no' | 'available' | 'limited' | 'not_available' | 'known';
  effectiveValue: 'unknown' | 'yes' | 'no' | 'available' | 'limited' | 'not_available' | 'known';
  needsReview: boolean;
  details: string;
  sourceKind: 'unknown' | 'organizer_assertion' | 'event_observation' | 'venue_observation' | 'external_reference';
  sourceReference: string;
  reviewedAt?: string;
  expiresAt?: string;
  correctionReason: string;
  recordedAt?: string;
}

export interface AccessWorksheetDTO {
  eventId?: string;
  placeId?: string;
  placeName?: string;
  evaluatedAt: string;
  entries: AccessInformationRevisionDTO[];
}

export interface ActInputDTO {
  id: string;
  label: string;
  sourceType: 'mic' | 'di' | 'line';
  micDi: string;
  stand: string;
  phantomPower: boolean;
  notes: string;
  sharedKey: string;
}

export interface ActTechSheetDTO {
  actId: string;
  actName: string;
  attached: boolean;
  version: number;
  monitorNotes: string;
  backlineBrought: string;
  backlineNeeded: string;
  stagePlotUrl: string | null;
  inputs: ActInputDTO[];
}

export interface AnnouncementDTO {
  id: string;
  subject: string;
  body: string;
  status: 'draft' | 'scheduled' | 'cancelled' | 'dispatching' | 'dispatched';
  scheduledFor?: string;
  cancelledAt?: string;
  dispatchedAt?: string;
  recipientCount: number;
  withheldCount: number;
  estimatedCostCents: number;
  createdAt: string;
  updatedAt: string;
  deliveryStatusCounts: Record<string, number>;
  channelHandoffs: ChannelHandoffDTO[];
  deliveryPath?: 'native' | 'listmonk';
  listmonkStatusCounts: Record<string, number>;
}

export interface AnnouncementPreviewDTO {
  subject: string;
  body: string;
  recipientCount: number;
  estimatedCostCents: number;
  deliveryPath: 'native' | 'listmonk';
  withheldCount: number;
  listmonkConfigured: boolean;
}

export interface AvailabilityOptionDTO {
  id: string;
  startsAt: string;
  endsAt: string | null;
  timezone: string;
}

export interface AvailabilityPollDTO {
  id: string;
  prompt: string;
  status: 'open' | 'closed';
  showNames: boolean;
  closesAt: string | null;
  chosenOptionId: string | null;
  options: AvailabilityOptionDTO[];
  responses?: AvailabilityResponseDTO[];
  totals: Record<string, Record<string, number>>;
  ownResponse?: AvailabilityResponseDTO;
}

export interface AvailabilityResponseDTO {
  displayName: string;
  privateNote?: string;
  answers: Record<string, 'yes' | 'if_need_be' | 'no'>;
}

export interface BacklinePreviewDTO {
  announcementId: string;
  announcementStatus: 'draft' | 'scheduled' | 'cancelled' | 'dispatching' | 'dispatched';
  approved: boolean;
  subject: string;
  body: string;
  contentRevision: string;
  contentLength: number;
  contentLimit: number;
  mentionPolicy: 'none';
  deliverAt: string;
  expiresAt: string;
  adapterConfigured: boolean;
  binding: ChannelBindingDTO | null;
  handoff: ChannelHandoffDTO | null;
  blockers: ('announcement_not_approved' | 'no_active_binding' | 'content_too_long' | 'adapter_not_configured' | 'already_handed_off')[];
}

export interface ChannelBindingDTO {
  id: string;
  channel: 'backline';
  label: string;
  serverId: string;
  channelId: string;
  mentionPolicy: 'none';
  active: boolean;
  createdAt: string;
  revokedAt?: string;
}

export interface ChannelHandoffDTO {
  id: string;
  bindingId: string;
  bindingLabel: string;
  occurrenceKey: string;
  contentRevision: string;
  operation: 'publish' | 'cancel';
  status: 'pending' | 'sending' | 'accepted' | 'rejected' | 'uncertain' | 'failed' | 'cancelled' | 'expired';
  attemptCount: number;
  lastError?: string;
  receiverStatus?: string;
  receiverReference?: string;
  deliverAt: string;
  expiresAt: string;
  acknowledgedAt?: string;
  cancelRequestedAt?: string;
  deliveryOutcome?: 'delivered' | 'failed' | 'uncertain' | 'cancelled';
  deliveryOutcomeAt?: string;
  createdAt: string;
  updatedAt: string;
}

export interface CommitmentDTO {
  id: string;
  workspaceId: string;
  eventId?: string;
  contactId?: string;
  title: string;
  description: string;
  dueAt?: string;
  status: 'open' | 'done' | 'cancelled';
  ownerPersonId?: string;
  createdByPersonId: string;
  completedAt?: string;
  completedByPersonId?: string;
  createdAt: string;
  updatedAt: string;
}

export interface ConsentGrantDTO {
  id: string;
  channel: string;
  recipientAddress: string;
  purpose: string;
  scope: string;
  disclosureVersion: string;
  source: 'explicit_form' | 'operator_recorded' | 'kork_receipt';
  grantedAt: string;
  verifiedAt?: string;
  withdrawnAt?: string;
  withdrawalReason?: string;
}

export interface ContactDTO {
  id: string;
  workspaceId: string;
  displayName: string;
  email?: string;
  phone?: string;
  notes: string;
  tags: string[];
  createdAt: string;
  updatedAt: string;
}

export interface CulturalImportActionDTO {
  id: string;
  candidateId: string;
  mode: 'create' | 'correction';
  eventId: string;
  occurrenceId?: string;
  createdOccurrenceId?: string;
  appliedAt: string;
  rolledBackAt?: string;
}

export interface CulturalImportCandidateDTO {
  id: string;
  row: number;
  sourceRecordId: string;
  title: string;
  description?: string;
  startsAt: string;
  endsAt?: string;
  timezone: string;
  status: string;
  venueName?: string;
  locality?: string;
  region?: string;
  country?: string;
  matches: CulturalImportMatchDTO[];
  ambiguous: boolean;
  matchesTruncated: boolean;
}

export interface CulturalImportMatchDTO {
  occurrenceId: string;
  eventId: string;
  name: string;
  startsAt: string;
  status: string;
  updatedAt: string;
}

export interface CulturalImportPreviewDTO {
  id: string;
  workspaceId: string;
  schema: string;
  sourceId: string;
  contentSha256: string;
  createdAt: string;
  candidates: CulturalImportCandidateDTO[];
  errors: CulturalImportPreviewErrorDTO[];
  actions: CulturalImportActionDTO[];
}

export interface CulturalImportPreviewErrorDTO {
  row: number;
  field?: string;
  code: string;
}

export interface CulturalProfileDTO {
  id: string;
  workspaceId: string;
  kind: string;
  displayName: string;
  description: string;
  publicUri?: string;
  publicCid?: string;
  createdByPersonId: string;
  createdAt: string;
  updatedAt: string;
}

export interface CurrentUserDTO {
  id: string;
  email: string;
  displayName: string | null;
  workspaces: WorkspaceSummaryDTO[];
  invitations: PendingInvitationDTO[];
}

export interface CurrentWorkspaceDTO {
  id: string;
  name: string;
  role: 'owner' | 'organizer' | 'finance' | 'door' | 'crew' | 'member' | 'participant';
  members: MemberDTO[];
  invitations: InvitationDTO[];
  blockedReason: string | null;
}

export interface DevEmailOutboxMessageDTO {
  id: string;
  recipientEmail: string;
  subject: string;
  body: string;
  relatedType: string;
  relatedId: string | null;
  createdAt: string;
}

export interface DoorLinkCheckInsDTO {
  label: string;
  count: number;
}

export interface DoorLinkDTO {
  id: string;
  label: string;
  validFrom: string;
  validUntil: string;
  revokedAt: string | null;
  checkedInCount: number;
}

export interface DoorShowDTO {
  title: string;
  startsAt: string;
  timeZone: string | null;
  locationDisplay: string;
}

export interface DoorTicketDTO {
  id: string;
  code: string;
  displayName: string | null;
  admissionEligible: boolean;
  refusal: string | null;
  status: 'reserved' | 'checked_in';
  checkedInAt: string | null;
  alreadyCheckedIn: boolean;
}

export interface EventAccessHistoryDTO {
  topic: 'entry' | 'bathrooms' | 'seating' | 'sensory' | 'transit' | 'contact';
  revisions: AccessInformationRevisionDTO[];
  nextBefore?: number;
}

export interface EventArchiveDTO {
  id: string;
  eventId: string;
  reportId: string;
  settlementId: string;
  seededEventId?: string;
  status: 'private';
  noteCount: number;
  participants: EventArchiveParticipantDTO[];
  staffingItems: EventArchiveStaffingItemDTO[];
  notes: EventArchiveNoteDTO[];
  createdAt: string;
  updatedAt: string;
}

export interface EventArchiveNoteDTO {
  id: string;
  archiveId: string;
  body: string;
  createdByPersonId: string;
  createdAt: string;
}

export interface EventArchiveParticipantDTO {
  id: string;
  archiveId: string;
  sourceApplicationId: string;
  roleName: string;
  participantName: string;
  status: 'accepted' | 'confirmed';
  createdAt: string;
}

export interface EventArchiveStaffingItemDTO {
  id: string;
  archiveId: string;
  sourceStaffingItemId: string;
  title: string;
  kind: 'task' | 'shift';
  status: 'open' | 'assigned' | 'completed' | 'cancelled';
  assigneeName?: string;
  createdAt: string;
}

export interface EventDTO {
  endsAt: string | null;
  id: string;
  workspaceId: string;
  title: string;
  startsAt: string;
  timeZone: string | null;
  publicDescription: string;
  locationDisplay: string;
  imageUrl: string | null;
  canUploadImage: boolean;
  ticketAllocation: number;
  pricingMode: 'free' | 'fixed';
  ticketPriceCents: number;
  ticketCurrency: string;
  refundNote: string;
  refundPolicy: string;
  reservedCount: number;
  checkedInCount: number;
  staffingOpenCount: number;
  staffingAssignedCount: number;
  staffingCompletedCount: number;
  staffingCancelledCount: number;
  status: 'draft' | 'published' | 'postponed' | 'cancelled' | 'end_of_night';
  cancelledAt: string | null;
  publicSlug: string | null;
  publicUrl: string | null;
  hiddenReason: string | null;
}

export interface EventEmailDTO {
  subject: string;
  body: string;
  toSend: number;
  waiting: number;
  held: number;
  sent: number;
  failed: string[];
}

export interface EventEmailsDTO {
  guests: EventEmailDTO;
  crew: EventEmailDTO;
}

export interface EventFinanceLineDTO {
  id: string;
  eventId: string;
  entryType: 'budget' | 'payable' | 'actual_payment';
  direction: 'income' | 'expense';
  amountCents: number;
  currency: string;
  label: string;
  reason: string;
  dueAt?: string;
  occurredAt?: string;
  payableLineId?: string;
  correctsLineId?: string;
  createdByPersonId: string;
  createdByName: string | null;
  createdAt: string;
}

export interface EventInputListDTO {
  eventId: string;
  eventTitle: string;
  canEdit: boolean;
  orderVersion: number;
  acts: ActTechSheetDTO[];
  retained?: ActTechSheetDTO[];
  channels: InputChannelDTO[];
}

export interface EventOccurrenceDTO {
  id: string;
  workspaceId: string;
  eventId: string;
  placeId?: string;
  name: string;
  description: string;
  startsAt: string;
  endsAt?: string;
  allDay: boolean;
  timezone?: string;
  status: 'scheduled' | 'rescheduled' | 'postponed' | 'cancelled';
  publicUri?: string;
  publicCid?: string;
  credits: OccurrenceCreditDTO[];
  createdByPersonId: string;
  createdAt: string;
  updatedAt: string;
}

export interface EventParticipantDTO {
  applicationId: string;
  roleId: string;
  roleName: string;
  applicantName: string;
  applicantEmail: string;
  status: 'accepted' | 'confirmed';
  updatedAt: string;
}

export interface EventReportDTO {
  doorLinks?: DoorLinkCheckInsDTO[];
  id: string;
  eventId: string;
  title: string;
  startsAt: string;
  publicUrl: string;
  ticketAllocation: number;
  ticketsReserved: number;
  ticketsCheckedIn: number;
  noShows: number;
  settlementSummary?: EventSettlementSummaryDTO;
  generatedAt: string;
  generatedByMemberEmail: string;
}

export interface EventRoleApplicationDTO {
  id: string;
  eventId: string;
  roleId: string;
  applicantName: string;
  applicantEmail: string;
  message: string;
  status: 'submitted' | 'under_review' | 'accepted' | 'waitlisted' | 'rejected' | 'withdrawn' | 'confirmed';
  reviewedByPersonId?: string;
  reviewedAt?: string;
  createdAt: string;
  updatedAt: string;
  accountLinked: boolean;
  access?: 'none' | 'invited' | 'member';
}

export interface EventRoleDTO {
  id: string;
  eventId: string;
  name: string;
  description: string;
  capacity: number;
  public: boolean;
  active: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface EventSettlementAdjustmentDTO {
  id: string;
  settlementId: string;
  amountCents: number;
  label: string;
  reason: string;
  createdByPersonId: string;
  createdByName: string | null;
  createdAt: string;
}

export interface EventSettlementDTO {
  id: string;
  eventId: string;
  currency: string;
  grossPaidRevenueCents: number;
  paidTicketCount: number;
  pendingTicketCount: number;
  cancelledTicketCount: number;
  freeTicketCount: number;
  reservedCount: number;
  adjustmentTotalCents: number;
  netTotalCents: number;
  status: 'open' | 'finalized';
  generatedAt: string;
  finalizedAt?: string;
  finalizedByPersonId?: string;
  finalizedByName: string | null;
  adjustments: EventSettlementAdjustmentDTO[];
}

export interface EventSettlementSummaryDTO {
  currency: string;
  grossPaidRevenueCents: number;
  paidTicketCount: number;
  pendingTicketCount: number;
  cancelledTicketCount: number;
  freeTicketCount: number;
  reservedCount: number;
}

export interface EventStaffingClaimDTO {
  id: string;
  personId: string;
  name: string;
  source: 'self' | 'organizer';
  createdAt: string;
}

export interface EventStaffingItemDTO {
  id: string;
  eventId: string;
  title: string;
  kind: 'task' | 'shift';
  notes: string;
  participantRequirements: string;
  startsAt?: string;
  endsAt?: string;
  assignedPersonId?: string;
  assignedApplicationId?: string;
  assigneeName?: string;
  status: 'open' | 'assigned' | 'completed' | 'cancelled';
  createdAt: string;
  updatedAt: string;
  completedAt?: string;
  completedByPersonId?: string;
  capacity: number;
  claimsOpen: boolean;
  releaseCutoffHours: number;
  claimRoleIds: string[];
  filledCount: number;
  claims: EventStaffingClaimDTO[];
}

export interface EventTemplateDTO {
  id: string;
  workspaceId: string;
  name: string;
  title: string;
  publicDescription: string;
  locationDisplay: string;
  ticketAllocation: number;
  pricingMode: 'free' | 'fixed';
  ticketPriceCents: number;
  ticketCurrency: string;
  privateNotes: string;
  createdAt: string;
  updatedAt: string;
}

export interface FreeTicketDTO {
  id: string;
  displayName: string | null;
  email: string;
  checkedInAt: string | null;
}

export interface InputChannelDTO {
  number: number;
  sharedKey: string;
  uses: InputUseDTO[];
}

export interface InputUseDTO {
  actName: string;
  id: string;
  label: string;
  sourceType: 'mic' | 'di' | 'line';
  micDi: string;
  stand: string;
  phantomPower: boolean;
  notes: string;
  sharedKey: string;
}

export interface InvitationCreatedDTO {
  id: string;
  workspaceId: string;
  email: string;
  role: 'owner' | 'organizer' | 'finance' | 'door' | 'crew' | 'member' | 'participant';
  token: string;
}

export interface InvitationDTO {
  id: string;
  email: string;
  displayName?: string;
  role: 'owner' | 'organizer' | 'finance' | 'door' | 'crew' | 'member' | 'participant';
  token?: string;
  acceptedAt: string | null;
}

export interface KorkReceiverPolicy {
  listUrl: string;
  sender: string;
  purpose: string;
  disclosure: string;
}

export interface LifecycleIntentActionDTO {
  id: string;
  actionKind: 'public_record' | 'provider_ticket' | 'operational_notice' | 'refund';
  destination: string;
  status: 'pending' | 'running' | 'succeeded' | 'retryable' | 'unknown' | 'failed' | 'superseded';
  attemptCount: number;
  dispatchApproved: boolean;
  nextAttemptAt?: string;
  finishedAt?: string;
  failureCategory?: string;
  createdAt: string;
  updatedAt: string;
}

export interface LifecycleIntentDTO {
  id: string;
  workspaceId: string;
  eventId: string;
  occurrenceId: string;
  kind: 'cancellation' | 'reschedule';
  reason: string;
  targetRevision: string;
  status: 'approved' | 'superseded';
  approvedByPersonId: string;
  expectedPublicCid: string;
  createdAt: string;
  supersededAt?: string;
  actions: LifecycleIntentActionDTO[];
}

export interface LifecycleNoticeDTO {
  id: string;
  changeId: string;
  subject: string;
  body: string;
  queuedAt: string;
  recipients: LifecycleNoticeDeliveryDTO[];
  reviews: LifecycleNoticeReviewDTO[];
}

export interface LifecycleNoticeDeliveryDTO {
  email: string;
  status: string;
  attempts: number;
  feedback: string;
}

export interface LifecycleNoticePreviewDTO {
  changeId: string;
  occurrenceId: string;
  revision: string;
  publicCid: string;
  audiences: ('ticket_holders' | 'assigned_crew')[];
  subject: string;
  body: string;
  recipients: LifecycleNoticeRecipientDTO[];
  previewHash: string;
}

export interface LifecycleNoticeRecipientDTO {
  email: string;
  sourceType: 'ticket' | 'crew_person' | 'crew_application';
  suppressed: boolean;
}

export interface LifecycleNoticeReviewDTO {
  id: string;
  note: string;
  recordedAt: string;
  recipients: LifecycleNoticeDeliveryDTO[];
}

export interface ListmonkBindingDTO {
  id: string;
  label: string;
  listId: number;
  templateId: number;
  senderAddress: string;
  disclosureVersion: string;
  korkPolicy: KorkReceiverPolicy | null;
  active: boolean;
  createdAt: string;
  revokedAt?: string;
}

export interface MemberAuthorityDTO {
  id: string;
  role: 'owner' | 'organizer' | 'finance' | 'door' | 'crew' | 'member' | 'participant';
  expiresAt?: string;
  revokedAt?: string;
}

export interface MemberDTO {
  personId: string;
  id: string;
  email: string;
  displayName: string | null;
  role: 'owner' | 'organizer' | 'finance' | 'door' | 'crew' | 'member' | 'participant';
  accessState: 'active' | 'expired' | 'revoked';
  expiresAt?: string;
  revokedAt?: string;
}

export interface MobileAuthDebugDTO {
  hasAccessToken: boolean;
  hasRefreshToken: boolean;
  recognized: boolean;
  personId: string;
}

export interface MoneyAmountDTO {
  currency: string;
  amountCents: number;
}

export interface MoneySummaryDraftDTO {
  entries: MoneySummaryEntryDTO[];
  unpaid: MoneyAmountDTO[];
  remainder: 'next_show' | 'organizers' | 'unspecified';
  revision: string;
  settlementFinalizedAt: string | null;
  published: PublicMoneySummaryDTO | null;
}

export interface MoneySummaryEntryDTO {
  key: string;
  label: string;
  direction: 'income' | 'expense';
  amountCents: number;
  currency: string;
  category: 'tickets' | 'door' | 'bar' | 'merch' | 'donations' | 'other_income' | 'performers' | 'venue' | 'crew' | 'equipment' | 'promotion' | 'fees' | 'donated' | 'other_costs';
}

export interface NotificationEventDTO {
  id: string;
  eventId?: string;
  recipientEmail: string;
  notificationType: string;
  relatedType: string;
  relatedId?: string;
  subject: string;
  preview: string;
  status: 'queued';
  createdAt: string;
}

export interface OccurrenceAccessComparisonDTO {
  eventId: string;
  workspaceId: string;
  evaluatedAt: string;
  occurrence: AccessComparisonOccurrenceDTO;
  event: AccessWorksheetDTO;
  venue: AccessWorksheetDTO | null;
}

export interface OccurrenceCreditDTO {
  profileId: string;
  displayName: string;
  role: string;
  sortOrder: number;
}

export interface PaidReservationDTO {
  ticketId: string;
  ticketCode: string;
  ticketUrl: string;
  checkoutSessionId: string;
  checkoutUrl: string;
  checkoutStatus: 'ready' | 'paid' | 'pending_reconciliation' | 'expired' | 'reconciliation_required';
}

export interface PaidTicketDTO {
  id: string;
  displayName: string | null;
  email: string;
  amountCents: number;
  currency: string;
  paymentStatus: 'paid' | 'refunded';
  checkedInAt: string | null;
  refund: TicketRefundDTO | null;
  canRefund: boolean;
  canMarkPaidBack: boolean;
}

export interface ParticipantAssignmentDTO {
  eventId: string;
  eventTitle: string;
  staffingItemId: string;
  title: string;
  kind: 'task' | 'shift';
  startsAt?: string;
  endsAt?: string;
  timeZone: string | null;
  status: 'open' | 'assigned' | 'completed';
  participantRequirements: string;
}

export interface ParticipantCommitmentDTO {
  id: string;
  eventId: string;
  eventTitle: string;
  title: string;
  dueAt?: string;
  timeZone: string | null;
  status: 'open' | 'done' | 'cancelled';
}

export interface ParticipantOpenShiftDTO {
  staffingItemId: string;
  eventId: string;
  eventTitle: string;
  title: string;
  startsAt: string;
  endsAt: string;
  timeZone: string | null;
  participantRequirements: string;
  remainingPlaces: number;
  claimed: boolean;
  canRelease: boolean;
  organizerManaged: boolean;
  releaseDeadline: string;
}

export interface ParticipantPortalDTO {
  assignments: ParticipantAssignmentDTO[];
  commitments: ParticipantCommitmentDTO[];
}

export interface PaymentAccountDTO {
  available: boolean;
  status: 'none' | 'needs_details' | 'checking' | 'ready' | 'blocked' | 'disconnected';
  accountId: string | null;
  country: string | null;
  checkedAt: string | null;
  countryFixed: boolean;
  salesStopped: boolean;
}

export interface PaymentAccountSetupDTO {
  url: string;
}

export interface PaymentProblemDTO {
  id: string;
  reason: 'missing_ticket_or_session' | 'invalid_ticket' | 'unknown_ticket' | 'invalid_attempt' | 'missing_attempt' | 'unknown_attempt' | 'attempt_mismatch' | 'session_mismatch' | 'event_closed' | 'payment_not_paid' | 'amount_mismatch' | 'currency_mismatch' | 'payment_tuple_mismatch' | 'ticket_not_pending' | 'paid_after_release' | 'partly_refunded' | 'refund_failed' | 'disputed' | 'refunded_after_close' | 'account_disconnected';
  receivedAt: string;
  amountReceivedCents: number | null;
  currency: string | null;
  ticket: PaymentProblemTicketDTO | null;
  handledAt: string | null;
  handledBy: string | null;
}

export interface PaymentProblemTicketDTO {
  id: string;
  displayName: string | null;
  paymentStatus: 'free' | 'pending' | 'paid' | 'cancelled' | 'refunded';
  amountCents: number;
  currency: string;
}

export interface PendingInvitationDTO {
  id: string;
  workspaceName: string;
  role: 'crew' | 'member' | 'participant';
  invitedBy: string | null;
}

export interface PublicArchiveItemDTO {
  id: string;
  eventId: string;
  replacesItemId?: string;
  kind: 'credit' | 'link';
  title: string;
  attributionName: string;
  attributionUrl?: string;
  externalUrl?: string;
  intendedUse: 'link_only' | 'display_credit';
  rightsAssertion: 'owned' | 'licensed' | 'permission_asserted' | 'public_domain';
  evidenceReference: string;
  status: 'approved' | 'corrected' | 'unavailable';
  unavailableReason: string;
  approvedAt: string;
  createdAt: string;
}

export interface PublicClosedShowDTO {
  title: string;
  startsAt: string;
  timeZone: string | null;
  publicSlug: string;
  moneySummary: PublicMoneySummaryDTO;
}

export interface PublicDiscoveryHandoffDTO {
  kind: 'local' | 'none';
  reason?: string;
  eventSlug?: string;
  reservationPath?: string;
}

export interface PublicDiscoveryLocationDTO {
  name: string;
  locality?: string;
  region?: string;
  country?: string;
  latitude?: string;
  longitude?: string;
}

export interface PublicDiscoveryOccurrenceDTO {
  uri: string;
  source: PublicDiscoverySourceDTO;
  name: string;
  description?: string;
  startsAt: string;
  endsAt?: string;
  timezone?: string;
  status: string;
  projectionStatus: 'active' | 'deleted' | 'unavailable';
  location?: PublicDiscoveryLocationDTO;
  handoff: PublicDiscoveryHandoffDTO;
}

export interface PublicDiscoverySourceDTO {
  did: string;
  uri: string;
  handle?: string;
}

export interface PublicEventDTO {
  endsAt: string | null;
  id: string;
  title: string;
  startsAt: string;
  timeZone: string | null;
  movedFrom: string | null;
  publicDescription: string;
  locationDisplay: string;
  imageUrl: string | null;
  pricingMode: 'free' | 'fixed';
  ticketPriceCents: number;
  ticketCurrency: string;
  refundPolicy: string;
  status: 'published' | 'postponed' | 'cancelled' | 'over';
  publicSlug: string;
  publicUrl: string;
  remainingTickets: number;
  isFull: boolean;
  reportEmail: string | null;
}

export interface PublicEventSummaryDTO {
  id: string;
  title: string;
  startsAt: string;
  timeZone: string | null;
  publicDescription: string;
  locationDisplay: string;
  imageUrl?: string;
  workspaceName: string;
  pricingMode: 'free' | 'fixed';
  ticketPriceCents: number;
  ticketCurrency: string;
  remainingTickets: number;
  isFull: boolean;
  applicationsOpen: boolean;
  status: 'published';
  publicSlug: string;
  publicUrl: string;
}

export interface PublicMoneyCategoryDTO {
  category: 'tickets' | 'door' | 'bar' | 'merch' | 'donations' | 'other_income' | 'performers' | 'venue' | 'crew' | 'equipment' | 'promotion' | 'fees' | 'donated' | 'other_costs';
  amountCents: number;
}

export interface PublicMoneyCurrencyDTO {
  currency: string;
  in: PublicMoneyCategoryDTO[];
  out: PublicMoneyCategoryDTO[];
  inCents: number;
  outCents: number;
  remainderCents: number;
}

export interface PublicMoneySummaryDTO {
  currencies: PublicMoneyCurrencyDTO[];
  remainder: 'next_show' | 'organizers' | 'unspecified';
  publishedAt: string;
  outOfDate: boolean;
}

export interface ReminderEventDTO {
  id: string;
  workspaceId: string;
  eventId?: string;
  sourceType: 'commitment' | 'staffing';
  sourceId: string;
  reminderType: 'commitment.due' | 'staffing.upcoming' | 'staffing.unassigned';
  recipientEmail: string;
  dueAt: string;
  notificationEventId?: string;
  status: 'queued';
  subject: string;
  preview: string;
  createdAt: string;
}

export interface SignupResultDTO {
  verificationRequired: boolean;
  email: string;
}

export interface TicketDTO {
  id: string;
  eventId: string;
  email: string;
  displayName: string | null;
  code: string;
  ticketUrl: string;
  status: 'reserved' | 'checked_in';
  paymentStatus: 'free' | 'pending' | 'paid' | 'cancelled' | 'refunded';
  amountCents: number;
  currency: string;
  checkedInAt: string | null;
  eventCancelled: boolean;
  eventPostponed: boolean;
  refundFailed: boolean;
  paidBackOutside: boolean;
  refundPolicy: string;
  show: TicketShowDTO | null;
}

export interface TicketRefundDTO {
  status: 'requested' | 'held' | 'succeeded' | 'failed' | 'partly_refunded' | 'paid_back';
  reason: 'low_balance' | 'processing' | 'disputed' | 'already_refunded' | 'partly_refunded' | 'account_disconnected' | 'card_unavailable' | 'cancelled' | 'refused' | null;
  amountCents: number;
  updatedAt: string;
}

export interface TicketReservationDTO {
  ticketUrl: string;
  id: string;
  eventId: string;
  email: string;
  displayName: string | null;
  code: string;
  status: 'reserved' | 'checked_in';
  paymentStatus: 'free' | 'pending' | 'paid' | 'cancelled' | 'refunded';
  amountCents: number;
  currency: string;
  checkedInAt: string | null;
  eventCancelled: boolean;
  eventPostponed: boolean;
  refundFailed: boolean;
  paidBackOutside: boolean;
  refundPolicy: string;
  show: TicketShowDTO | null;
}

export interface TicketShowDTO {
  title: string;
  startsAt: string;
  timeZone: string | null;
  movedFrom: string | null;
  locationDisplay: string;
  publicUrl: string | null;
}

export interface VenueAccessPlaceDTO {
  id: string;
  name: string;
}

export interface VenueAccessPlaceIndexDTO {
  places: VenueAccessPlaceDTO[];
  nextAfter?: string;
}

export interface WorkspaceArchiveSummaryDTO {
  id: string;
  eventId: string;
  title: string;
  startsAt: string;
  timeZone: string | null;
  locationDisplay: string;
  noteCount: number;
  reportId: string;
  settlementId: string;
  seededEventId?: string;
  createdAt: string;
  updatedAt: string;
}

export interface WorkspaceDTO {
  id: string;
  name: string;
  role: 'owner' | 'organizer' | 'finance' | 'door' | 'crew' | 'member' | 'participant';
}

export interface WorkspaceSummaryDTO {
  id: string;
  name: string;
  role: 'owner' | 'organizer' | 'finance' | 'door' | 'crew' | 'member' | 'participant';
}
