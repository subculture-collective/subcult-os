// @vitest-environment jsdom
import { screen } from '@testing-library/react';
import { expect, it } from 'vitest';
import { fakeApi, pageText, refuse, renderAt } from '../test/dom';
import { InviteView } from './InviteView';

const accept = 'POST /api/invitations/abc/accept';
const refresh = 'POST /api/auth/refresh';

it('opens the workspace that was joined, with nothing else to press', async () => {
  fakeApi({ [accept]: { id: 'workspace-2', name: 'Back Room', role: 'participant' } });
  renderAt('/invite/abc', <InviteView token="abc" />);
  expect((await screen.findByRole('link', { name: 'Open the workspace' })).getAttribute('href')).toBe('/workspace?workspaceId=workspace-2');
  expect(pageText()).toContain('You joined Back Room.');
  expect(pageText()).toContain('Your role is participant.');
  for (const name of ['Sign in', 'Create account', 'Use another account']) expect(screen.queryByRole('link', { name })).toBeNull();
});

it('brings someone who is signed out back to the invitation', async () => {
  fakeApi({ [accept]: refuse(401, 'unauthorized'), [refresh]: refuse(401, 'unauthorized') });
  renderAt('/invite/abc', <InviteView token="abc" />);
  expect((await screen.findByRole('link', { name: 'Create account' })).getAttribute('href')).toBe('/signup?next=%2Finvite%2Fabc');
  expect(screen.getByRole('link', { name: 'Sign in' }).getAttribute('href')).toBe('/login?next=%2Finvite%2Fabc');
  expect(screen.queryByRole('alert')).toBeNull();
});

it('says why a link does not work', async () => {
  fakeApi({ [accept]: refuse(404, 'This invitation is no longer open.') });
  renderAt('/invite/abc', <InviteView token="abc" />);
  expect((await screen.findByRole('alert')).textContent).toBe('This invitation is no longer open.');
  expect(screen.getByRole('link', { name: 'Go to your workspace page' }).getAttribute('href')).toBe('/workspace');
});
