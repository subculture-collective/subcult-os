// Generated from the Go response types by make api-types. Do not edit.

export interface EventDTO {
  endsAt: string | null;
  id: string;
  workspaceId: string;
  title: string;
  startsAt: string;
  publicDescription: string;
  locationDisplay: string;
  imageUrl: string | null;
  ticketAllocation: number;
  pricingMode: 'free' | 'fixed';
  ticketPriceCents: number;
  ticketCurrency: string;
  reservedCount: number;
  checkedInCount: number;
  staffingOpenCount: number;
  staffingAssignedCount: number;
  staffingCompletedCount: number;
  staffingCancelledCount: number;
  status: 'draft' | 'published' | 'end_of_night';
  publicSlug: string | null;
  publicUrl: string | null;
}

export interface PublicEventDTO {
  endsAt: string | null;
  id: string;
  title: string;
  startsAt: string;
  publicDescription: string;
  locationDisplay: string;
  imageUrl: string | null;
  pricingMode: 'free' | 'fixed';
  ticketPriceCents: number;
  ticketCurrency: string;
  status: 'published';
  publicSlug: string;
  publicUrl: string;
  remainingTickets: number;
  isFull: boolean;
}

export interface PublicEventSummaryDTO {
  id: string;
  title: string;
  startsAt: string;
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
