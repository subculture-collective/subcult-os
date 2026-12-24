// @vitest-environment jsdom
import { fireEvent, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it } from 'vitest';
import type { DoorLinkDTO } from '../domain';
import { fakeApi, renderAt } from '../test/dom';
import { publishedEvent } from '../test/eventEditorApi';
import { DoorLinksView } from './DoorLinksView';

const links = '/api/events/event-1/door-links';
const link: DoorLinkDTO = { id: 'link-1', label: 'Front door', validFrom: '2026-06-13T22:00:00Z', validUntil: '2026-06-14T05:00:00Z', revokedAt: null, checkedInCount: 3 };

it('reads and shows the hours of a link in the zone of the show', async () => {
  const server = fakeApi({
    [`GET ${links}`]: [link],
    [`POST ${links}`]: { url: 'https://example.com/door-link/event-1#token' },
    'GET /api/events/event-1': { ...publishedEvent, timeZone: 'America/New_York' },
  });
  renderAt('/events/event-1/door-links', <DoorLinksView eventId="event-1" />);
  expect(await screen.findByText('Jun 13, 2026, 6:00 PM EDT – Jun 14, 2026, 1:00 AM EDT')).toBeTruthy();
  expect(screen.getByText(/^Times are in the show's time zone, America\/New York\./)).toBeTruthy();

  await userEvent.type(screen.getByLabelText('Link label'), 'Side door');
  fireEvent.change(screen.getByLabelText('Valid from'), { target: { value: '2026-03-08T02:30' } });
  fireEvent.change(screen.getByLabelText('Valid until'), { target: { value: '2026-03-08T06:00' } });
  await userEvent.click(screen.getByRole('button', { name: 'Create door link' }));
  expect((await screen.findByRole('alert')).textContent).toContain('This local time does not exist because the clock changes.');

  fireEvent.change(screen.getByLabelText('Valid from'), { target: { value: '2026-03-08T01:30' } });
  await userEvent.click(screen.getByRole('button', { name: 'Create door link' }));
  await waitFor(() => expect(server.sent(`POST ${links}`)).toEqual([{ label: 'Side door', validFrom: '2026-03-08T06:30:00.000Z', validUntil: '2026-03-08T10:00:00.000Z' }]));
});
