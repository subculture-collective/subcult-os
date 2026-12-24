// @vitest-environment jsdom
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import type { ParticipantPortalDTO } from '../domain';
import { fakeApi, pageText, refuse, renderAt } from '../test/dom';
import { ParticipantPortalView } from './ParticipantPortalView';

const portal: ParticipantPortalDTO = {
  assignments: [{ eventId: 'event-1', eventTitle: 'Night Market', staffingItemId: 'staffing-1', title: 'Soundcheck', kind: 'shift', startsAt: '2026-07-01T18:00:00Z', endsAt: '2026-07-01T19:00:00Z', timeZone: 'Asia/Tokyo', status: 'assigned', participantRequirements: 'Bring a DI and arrive early.' }],
  commitments: [{ id: 'commitment-1', eventId: 'event-1', eventTitle: 'Night Market', title: 'Bring cables', dueAt: '2026-07-01T17:00:00Z', timeZone: 'Asia/Tokyo', status: 'open' }],
};

describe('participant portal', () => {
  it('lists the assignments and commitments of the person signed in', async () => {
    fakeApi({ 'GET /api/me/participant-portal': portal });
    renderAt('/participant', <ParticipantPortalView />);
    await screen.findByText('Soundcheck');
    for (const shown of ['Your event work', 'Bring a DI and arrive early.', 'Bring cables', 'Jul 2, 2026, 3:00 AM GMT+9 – Jul 2, 2026, 4:00 AM GMT+9', 'Due Jul 2, 2026, 2:00 AM GMT+9', 'Download shifts (.ics)', 'cannot be revoked remotely', 'Shifts you can claim']) expect(pageText()).toContain(shown);
  });

  it('drops the assignments when a refresh is refused', async () => {
    const server = fakeApi({ 'GET /api/me/participant-portal': portal });
    renderAt('/participant', <ParticipantPortalView />);
    await screen.findByText('Soundcheck');
    server.routes['GET /api/me/participant-portal'] = refuse(403, 'forbidden');
    await userEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    expect((await screen.findByRole('alert')).textContent).toBe('You do not have access to this.');
    for (const gone of ['Shifts you can claim', 'Soundcheck', 'Bring cables']) expect(pageText()).not.toContain(gone);
  });
});
