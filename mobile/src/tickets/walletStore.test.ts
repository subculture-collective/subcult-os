import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { TicketDTO } from '@/api/types';

const phone = vi.hoisted(() => ({ value: null as string | null, broken: false }));
vi.mock('@/modules/storage/persistedStore', () => ({
	loadPersistedValue: async () => {
		if (phone.broken) throw new Error('keychain is locked');
		return phone.value;
	},
	savePersistedValue: async (_key: string, value: string) => { phone.value = value; },
}));

import { findSavedTicket, loadSavedTickets, savePendingPaidTicket, saveTicketToWallet } from './walletStore';

const ticket: TicketDTO = {
	id: 'ticket-1', eventId: 'event-1', email: 'guest@example.test', displayName: 'Guest', code: 'aBc-1_x', ticketUrl: 'https://os.example.test/tickets/aBc-1_x',
	status: 'reserved', paymentStatus: 'free', amountCents: 0, currency: 'usd', checkedInAt: null,
	eventCancelled: false, eventPostponed: false, refundFailed: false, paidBackOutside: false, refundPolicy: '',
	show: { title: 'Basement Show', startsAt: '2026-06-20T02:00:00Z', timeZone: 'America/Chicago', movedFrom: null, locationDisplay: 'The Basement', publicUrl: 'https://os.example.test/e/basement-show' },
};

describe('tickets on this phone', () => {
	beforeEach(() => {
		phone.value = null;
		phone.broken = false;
	});

	it('keeps what a guest needs without reception', async () => {
		await saveTicketToWallet(ticket);
		expect(await findSavedTicket('aBc-1_x')).toMatchObject({ code: 'aBc-1_x', paymentStatus: 'free', show: { title: 'Basement Show', startsAt: '2026-06-20T02:00:00Z', locationDisplay: 'The Basement' } });
		expect(await findSavedTicket('ABC-1_X')).toBeNull();
	});

	it('replaces the copy of a ticket and keeps the others', async () => {
		await savePendingPaidTicket({ code: 'paid', email: 'guest@example.test', displayName: null, showTitle: 'Paid Show', ticketUrl: '', checkoutSessionId: 'cs_1' });
		await saveTicketToWallet(ticket);
		await saveTicketToWallet({ ...ticket, status: 'checked_in' });
		expect((await loadSavedTickets()).map((saved) => [saved.code, saved.status, saved.paymentStatus])).toEqual([['aBc-1_x', 'checked_in', 'free'], ['paid', 'reserved', 'pending']]);
	});

	it('does not fail when the phone cannot save, and does not lose what it has', async () => {
		await saveTicketToWallet(ticket);
		const warn = vi.spyOn(console, 'warn').mockImplementation(() => {});
		phone.broken = true;
		await expect(saveTicketToWallet({ ...ticket, code: 'second' })).resolves.toBeUndefined();
		expect(await findSavedTicket('aBc-1_x')).toBeNull();
		expect(warn).toHaveBeenCalledOnce();
		phone.broken = false;
		expect((await loadSavedTickets()).map((saved) => saved.code)).toEqual(['aBc-1_x']);
	});
});
