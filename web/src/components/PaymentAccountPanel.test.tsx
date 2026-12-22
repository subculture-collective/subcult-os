// @vitest-environment jsdom
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it } from 'vitest';
import type { PaymentAccountDTO, WorkspaceRole } from '../domain';
import { pageText, refuse, renderAt } from '../test/dom';
import { noPaymentAccount, workspaceApi } from '../test/workspaceApi';
import { WorkspaceView } from '../views/WorkspaceView';

// These run the panel on the workspace page, which shows its messages.
const read = 'GET /api/workspaces/workspace-1/payment-account';
const check = 'POST /api/workspaces/workspace-1/payment-account/check';
const setup = 'POST /api/workspaces/workspace-1/payment-account/setup';
const none: PaymentAccountDTO = { ...noPaymentAccount, available: true };
const started: PaymentAccountDTO = { ...none, status: 'needs_details', accountId: 'acct_1', country: 'US' };
const ready: PaymentAccountDTO = { ...started, status: 'ready', checkedAt: '2026-06-13T20:00:00Z', countryFixed: true };

async function openPanel(replies: Record<string, unknown>, { viewer = 'owner' as WorkspaceRole, search = '' } = {}) {
  const server = workspaceApi(viewer, replies);
  renderAt(`/workspace?workspaceId=workspace-1${search}`, <WorkspaceView />);
  const panel = async () => (await screen.findByText('Your Stripe account')).closest('section')!;
  await panel();
  return { server, panel };
}
const button = (panel: HTMLElement, name: string) => within(panel).getByRole('button', { name }) as HTMLButtonElement;

it('sends an owner to Stripe once they choose a country', async () => {
  const { server, panel } = await openPanel({ [read]: none, [setup]: { url: '#at-stripe' } });
  expect(button(await panel(), 'Connect Stripe').disabled).toBe(true);
  await userEvent.selectOptions(within(await panel()).getByLabelText(/Country/), 'United States');
  await userEvent.click(button(await panel(), 'Connect Stripe'));
  await waitFor(() => expect(window.location.hash).toBe('#at-stripe'));
  expect(server.sent(setup)).toEqual([{ country: 'US' }]);
});

it('asks Stripe for the state when someone comes back, once', async () => {
  const { server, panel } = await openPanel({ [read]: started, [check]: ready }, { search: '&stripe=back' });
  await waitFor(() => expect(pageText().match(/can take card payments/g)).toHaveLength(2));
  expect(server.sent(check)).toHaveLength(1);
  expect(window.location.search).toBe('?workspaceId=workspace-1');
  expect(within(await panel()).queryByRole('button', { name: 'Continue on Stripe' })).toBeNull();
  expect(within(await panel()).getByRole('link', { name: 'Open Stripe' })).toBeTruthy();
});

it('keeps the last known state when Stripe does not answer', async () => {
  const { panel } = await openPanel({ [read]: started, [check]: refuse(502, 'Stripe did not answer. Try again in a minute.') }, { search: '&stripe=back' });
  expect(screen.getByRole('alert').textContent).toContain('Stripe did not answer');
  expect(button(await panel(), 'Continue on Stripe').disabled).toBe(false);
});

it('explains an expired page and does not go back to Stripe by itself', async () => {
  const { server } = await openPanel({ [read]: started, [setup]: { url: '#at-stripe' } }, { search: '&stripe=expired' });
  expect(pageText()).toContain('That Stripe page had expired');
  expect([server.sent(setup), server.sent(check)]).toEqual([[], []]);
});

it('offers a new account when the old one turns out to be closed', async () => {
  const { server, panel } = await openPanel({ [read]: started, [setup]: refuse(409, 'This Stripe account is closed or no longer connected. Connect another one.') });
  server.routes[read] = { ...started, status: 'disconnected' };
  await userEvent.click(button(await panel(), 'Continue on Stripe'));
  await screen.findByRole('button', { name: 'Connect Stripe' });
  expect(screen.getByRole('alert').textContent).toContain('Connect another one');
});

it('warns before a different country starts a new account', async () => {
  const { panel } = await openPanel({ [read]: started });
  expect(pageText()).not.toContain('starts again');
  await userEvent.selectOptions(within(await panel()).getByLabelText(/Country/), 'United Kingdom');
  expect(pageText()).toContain('starts again with a new account');
});

it('says what connecting changes, and when sales have stopped', async () => {
  const { server, panel } = await openPanel({ [read]: ready });
  expect((await panel()).textContent).toContain('refund the payment in Stripe');
  expect((await panel()).textContent).not.toContain('not on sale');
  server.routes[check] = { ...ready, status: 'blocked', salesStopped: true };
  await userEvent.click(button(await panel(), 'Check with Stripe'));
  await waitFor(() => expect(pageText()).toContain('Paid tickets are not on sale until'));
  expect((await panel()).textContent).toContain('Tickets already sold stay valid');
});

it('lets finance see and check the account but not set it up', async () => {
  const { panel } = await openPanel({ [read]: started, [check]: ready }, { viewer: 'finance' });
  expect((await panel()).textContent).toContain('A workspace owner can set it up.');
  expect(within(await panel()).queryByRole('button', { name: 'Continue on Stripe' })).toBeNull();
  await userEvent.click(button(await panel(), 'Check with Stripe'));
  await waitFor(() => expect(pageText()).toContain('This Stripe account can take card payments.'));
});

it('is not shown to other roles, or where accounts cannot be connected', async () => {
  for (const [viewer, reply] of [['owner', noPaymentAccount], ['organizer', none], ['door', none], ['crew', none]] as const) {
    const server = workspaceApi(viewer, { [read]: reply });
    const { unmount } = renderAt('/workspace?workspaceId=workspace-1', <WorkspaceView />);
    await screen.findByText('Current workspace');
    if (viewer === 'owner') await waitFor(() => expect(server.sent(read)).toHaveLength(1));
    else expect(server.sent(read)).toEqual([]);
    expect(pageText()).not.toContain('Your Stripe account');
    unmount();
  }
});
