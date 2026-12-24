// @vitest-environment jsdom
import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { expect, it } from 'vitest';
import type { AnnouncementDTO, ConsentGrantDTO } from '../domain';
import { fromInputValue, toInputValue } from '../modules/showTime/showTime';
import { fakeApi, pageText, refuse, renderAt } from '../test/dom';
import { AnnouncementsView } from './AnnouncementsView';

const path = '/api/workspaces/workspace-1';

function announcement(values: Partial<AnnouncementDTO> = {}): AnnouncementDTO {
  return {
    id: 'a1', subject: 'Night Market', body: 'Doors at eight.', status: 'draft', recipientCount: 0, withheldCount: 0, estimatedCostCents: 0,
    createdAt: '2026-12-01T10:00:00Z', updatedAt: '2026-12-01T10:00:00Z', deliveryStatusCounts: {}, channelHandoffs: [], listmonkStatusCounts: {}, ...values,
  };
}

function grant(values: Partial<ConsentGrantDTO> = {}): ConsentGrantDTO {
  return { id: 'g1', channel: 'email', recipientAddress: 'fan@example.test', purpose: 'announcement', scope: '', disclosureVersion: 'v1', source: 'operator_recorded', grantedAt: '2026-12-01T10:00:00Z', ...values };
}

function open(announcements: AnnouncementDTO[], grants: ConsentGrantDTO[] = [], routes: Record<string, unknown> = {}) {
  const server = fakeApi({
    [`GET ${path}/announcements`]: announcements,
    [`GET ${path}/consent-grants`]: grants,
    [`GET ${path}/announcements/a1/preview`]: { subject: '', body: '', recipientCount: 2, estimatedCostCents: 0, deliveryPath: 'native', withheldCount: 0, listmonkConfigured: false },
    ...routes,
  });
  renderAt('/workspace/workspace-1/announcements', <AnnouncementsView workspaceId="workspace-1" />);
  return server;
}

const type = (label: string, value: string, within_ = screen as Pick<typeof screen, 'getByLabelText'>) => fireEvent.change(within_.getByLabelText(label), { target: { value } });
const press = (name: string) => fireEvent.click(screen.getByRole('button', { name }));

it('saves a draft, and then sends it at the chosen time to the people who confirmed', async () => {
  const server = open([], [grant({ verifiedAt: '2026-12-02T10:00:00Z' })]);
  await screen.findByText('1 confirmed');
  server.routes[`POST ${path}/announcements`] = () => { server.routes[`GET ${path}/announcements`] = [announcement()]; return announcement(); };
  type('Subject', 'Night Market');
  type('Text', 'Doors at eight.');
  press('Save draft');
  const card = within(await screen.findByRole('article', { name: 'Night Market' }));
  expect(server.sent(`POST ${path}/announcements`)).toEqual([{ subject: 'Night Market', body: 'Doors at eight.' }]);
  expect((screen.getByLabelText('Subject') as HTMLInputElement).value).toBe('');

  const schedule = card.getByRole('button', { name: 'Schedule…' }) as HTMLButtonElement;
  expect(schedule.disabled).toBe(true);
  type('Goes out on', '2030-05-01T20:00', card);
  fireEvent.click(schedule);
  expect(await card.findByText(/2 people would get it/)).toBeTruthy();
  const scheduledFor = fromInputValue('2030-05-01T20:00', undefined);
  server.routes[`POST ${path}/announcements/a1/schedule`] = () => {
    server.routes[`GET ${path}/announcements`] = [announcement({ status: 'scheduled', scheduledFor, updatedAt: '2026-12-02T10:00:00Z' })];
    return {};
  };
  press('Schedule');
  await screen.findByRole('button', { name: 'Change the time…' });
  expect(server.sent(`POST ${path}/announcements/a1/schedule`)).toEqual([{ scheduledFor }]);
  // The words are approved, so only the time can change.
  expect(screen.queryByRole('button', { name: 'Edit the text' })).toBeNull();
  expect((screen.getByLabelText('Goes out on') as HTMLInputElement).value).toBe(toInputValue(scheduledFor, undefined));
});

it('keeps what was typed when the draft is refused', async () => {
  open([announcement()], [], { [`PATCH ${path}/announcements/a1`]: refuse(400, 'Shorten the subject to 150 characters.') });
  await screen.findByRole('article', { name: 'Night Market' });
  press('Edit the text');
  const card = within(screen.getByRole('article', { name: 'Night Market' }));
  type('Subject', 'A longer subject', card);
  press('Save changes');
  expect((await screen.findByRole('alert')).textContent).toBe('Shorten the subject to 150 characters.');
  expect((card.getByLabelText('Subject') as HTMLInputElement).value).toBe('A longer subject');
});

it('cancels a scheduled announcement only after asking', async () => {
  const server = open([announcement({ status: 'scheduled', scheduledFor: '2030-05-01T20:00:00Z' })], [], { [`POST ${path}/announcements/a1/cancel`]: {} });
  fireEvent.click(await screen.findByRole('button', { name: 'Cancel this announcement…' }));
  expect(server.sent(`POST ${path}/announcements/a1/cancel`)).toEqual([]);
  press('Cancel this announcement');
  await screen.findByText('Announcement cancelled. Nobody gets it.');
  expect(server.sent(`POST ${path}/announcements/a1/cancel`)).toHaveLength(1);
});

it('says when an announcement is late, and what became of one that went out', async () => {
  open([
    announcement({ status: 'scheduled', scheduledFor: '2026-01-01T20:00:00Z' }),
    announcement({ id: 'a2', subject: 'Last month', status: 'dispatched', dispatchedAt: '2026-11-01T20:00:00Z', recipientCount: 3, deliveryStatusCounts: { accepted: 2, pending: 1 } }),
  ]);
  await screen.findByText(/has not gone out on time/);
  expect(within(screen.getByRole('article', { name: 'Last month' })).getByText('2 sent, 1 waiting')).toBeTruthy();
});

it('asks a person to confirm, and removes one from the list', async () => {
  const server = open([], [
    grant({ id: 'g2', recipientAddress: 'new@example.test' }),
    grant({ verifiedAt: '2026-12-02T10:00:00Z' }),
    // Asked again after unsubscribing, so not among the people who stopped.
    grant({ id: 'g3', withdrawnAt: '2026-11-02T10:00:00Z' }),
    grant({ id: 'g4', recipientAddress: 'gone@example.test', withdrawnAt: '2026-11-02T10:00:00Z' }),
  ], { [`POST ${path}/consent-grants`]: { id: 'g5', status: 'unverified' }, [`POST ${path}/consent-grants/g1/withdraw`]: { status: 'withdrawn' } });
  await screen.findByText('1 confirmed, 1 not answered yet');
  expect(screen.getByText('Removed or unsubscribed (1)')).toBeTruthy();
  type('Email address', ' friend@example.test ');
  press('Ask to confirm');
  await screen.findByText(/Email sent to friend@example.test/);
  expect(server.sent(`POST ${path}/consent-grants`)).toEqual([{
    channel: 'email', purpose: 'announcement', source: 'operator_recorded', recipientAddress: 'friend@example.test', disclosureVersion: 'subcult-os-confirmation-2026-12',
  }]);
  const listed = screen.getAllByText('fan@example.test')[0].closest('li') as HTMLElement;
  fireEvent.click(within(listed).getByRole('button', { name: 'Remove…' }));
  fireEvent.click(within(listed).getByRole('button', { name: 'Remove' }));
  await waitFor(() => expect(server.sent(`POST ${path}/consent-grants/g1/withdraw`)).toHaveLength(1));
});

it('shows only the refusal to a person without access', async () => {
  open([], [], { [`GET ${path}/announcements`]: refuse(403, 'forbidden') });
  await screen.findByText('You do not have access to this.');
  expect(pageText()).not.toContain('Write one');
});
