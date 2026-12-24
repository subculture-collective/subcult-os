import { describe, expect, it } from 'vitest';

import type { DoorTicketDTO } from '@/api/types';
import { scanFailure, scanResult, stillInView } from './scanResult';

const admitted: DoorTicketDTO = {
	id: 'ticket-1', code: 'aBc-1_x', displayName: 'Door Guest', admissionEligible: true, refusal: null,
	status: 'checked_in', checkedInAt: '2026-06-13T23:30:00Z', alreadyCheckedIn: false,
};
const failure = (status: number, message: string) => Object.assign(new Error(message), { status });

describe('scan results', () => {
	it('admits only the check-in that let the guest in', () => {
		expect(scanResult(admitted)).toEqual({ kind: 'admitted', title: 'Admitted', detail: 'Door Guest' });
		expect(scanResult({ ...admitted, displayName: null }).detail).toBe('Guest');
	});

	it('warns about a ticket that was used before, and says when', () => {
		const used = scanResult({ ...admitted, alreadyCheckedIn: true });
		expect(used.kind).toBe('used');
		expect(used.detail).toMatch(/^Door Guest came in with this ticket on .*2026/);
	});

	it('refuses a ticket that does not give entry, also after its guest came in', () => {
		const refusal = 'This ticket was cancelled or refunded, or was never paid for.';
		expect(scanResult({ ...admitted, alreadyCheckedIn: true, admissionEligible: false, refusal })).toEqual({ kind: 'refused', title: 'Do not admit', detail: refusal });
		expect(scanResult({ ...admitted, status: 'reserved' }).kind).toBe('refused');
	});

	it('checks a ticket again only after it left the camera', () => {
		const checked = { code: 'aBc-1_x', seenAt: 10_000 };
		expect(stillInView(checked, 'aBc-1_x', 10_600)).toBe(true);
		expect(stillInView(checked, 'aBc-1_x', 12_000)).toBe(false);
		expect(stillInView(checked, 'other', 10_100)).toBe(false);
	});

	it('passes on why the server refused the ticket', () => {
		expect(scanFailure(failure(404, 'ticket not found'))).toMatchObject({ kind: 'refused', detail: 'No ticket has this code.' });
		expect(scanFailure(failure(409, 'ticket not found for this event')).detail).toBe('This ticket is for another show.');
		expect(scanFailure(failure(409, 'This show was cancelled, so nobody can be checked in.'))).toMatchObject({ kind: 'refused', detail: 'This show was cancelled, so nobody can be checked in.' });
	});

	it.each([
		['no connection', new TypeError('Network request failed')],
		['a server error', failure(502, 'Request failed: 502')],
		['too many requests', failure(429, 'too many requests')],
		['an account without access', failure(403, 'forbidden')],
	])('says that nothing was checked after %s', (_name, caught) => {
		expect(scanFailure(caught)).toMatchObject({ kind: 'unchecked', title: 'Not checked' });
	});
});
