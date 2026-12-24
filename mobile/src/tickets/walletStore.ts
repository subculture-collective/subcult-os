import type { TicketDTO } from '@/api/types';
import { buildTicketWalletSnapshot, type TicketWalletSnapshot } from '@/modules/tickets/ticketJourney';
import { loadPersistedValue, savePersistedValue } from '@/modules/storage/persistedStore';

const walletKey = 'subcult_os_ticket_wallet';

export type SavedTicket = TicketWalletSnapshot;

export interface PendingPaidTicketInput {
  code: string;
  email: string;
  displayName: string | null;
  showTitle: string;
  ticketUrl: string;
  checkoutSessionId: string;
}

export async function loadSavedTickets(): Promise<SavedTicket[]> {
  const raw = await loadPersistedValue(walletKey);
  if (!raw) return [];
  try {
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? parsed : [];
  } catch {
    return [];
  }
}

/** The copy of a ticket on this phone, or null when there is none or it cannot be read. */
export async function findSavedTicket(code: string): Promise<SavedTicket | null> {
  try {
    return (await loadSavedTickets()).find((ticket) => ticket.code === code) ?? null;
  } catch {
    return null;
  }
}

// The ticket exists on the server and is in the guest's email. So a phone that cannot keep a
// copy must not hide the ticket, or stop the guest on the way to the payment.
async function keepTicket(saved: SavedTicket) {
  try {
    const others = (await loadSavedTickets()).filter((ticket) => ticket.code !== saved.code);
    await savePersistedValue(walletKey, JSON.stringify([saved, ...others].slice(0, 50)));
  } catch (caught) {
    console.warn('This phone could not save the ticket', caught);
  }
}

export async function saveTicketToWallet(ticket: TicketDTO) {
  await keepTicket(buildTicketWalletSnapshot({
    code: ticket.code,
    email: ticket.email,
    displayName: ticket.displayName,
    status: ticket.status,
    paymentStatus: ticket.paymentStatus,
    eventCancelled: ticket.eventCancelled,
    eventPostponed: ticket.eventPostponed,
    refundFailed: ticket.refundFailed,
    paidBackOutside: ticket.paidBackOutside,
    showTitle: ticket.show?.title,
    show: ticket.show && {
      title: ticket.show.title,
      startsAt: ticket.show.startsAt,
      timeZone: ticket.show.timeZone,
      movedFrom: ticket.show.movedFrom,
      locationDisplay: ticket.show.locationDisplay,
    },
    ticketUrl: ticket.ticketUrl,
  }));
}

export async function savePendingPaidTicket(ticket: PendingPaidTicketInput) {
  await keepTicket(buildTicketWalletSnapshot({ ...ticket, status: 'reserved', paymentStatus: 'pending' }));
}
