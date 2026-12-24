// @vitest-environment jsdom
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it, vi } from 'vitest';
import { fakeApi, refuse, renderAt } from '../test/dom';
import { AuthView } from './AuthView';

it.each([
  ['', '/workspace'],
  ['?next=%2Finvite%2Fone-use', '/invite/one-use'],
])('after signing in at /login%s goes to %s', async (search, destination) => {
  fakeApi({ 'POST /api/auth/login': {} });
  const location = { pathname: '/login', search, href: '' };
  vi.stubGlobal('location', location);
  renderAt(`/login${search}`, <AuthView />);
  await userEvent.type(screen.getByLabelText(/^Email/), 'host@example.test');
  await userEvent.type(screen.getByLabelText(/^Password/), 'a-long-password');
  await userEvent.click(screen.getByRole('button', { name: 'Sign in' }));
  await waitFor(() => expect(location.href).toBe(destination));
});

const requestVerification = 'POST /api/auth/request-verification';

async function signIn() {
  await userEvent.type(screen.getByLabelText(/^Email/), 'host@example.test');
  await userEvent.type(screen.getByLabelText(/^Password/), 'a-long-password');
  await userEvent.click(screen.getByRole('button', { name: 'Sign in' }));
}

it('offers a new link to someone who has not verified their email', async () => {
  const server = fakeApi({ 'POST /api/auth/login': refuse(403, 'email verification required'), [requestVerification]: { ok: true } });
  renderAt('/login', <AuthView />);
  await signIn();
  expect((await screen.findByRole('alert')).textContent).toContain('Verify your email before signing in.');
  await userEvent.click(screen.getByRole('button', { name: 'Send me a new link' }));
  expect((await screen.findByRole('status')).textContent).toContain('host@example.test still needs verifying');
  expect(server.sent(requestVerification)).toEqual([{ email: 'host@example.test' }]);
});

it('does not offer a link after a wrong password', async () => {
  fakeApi({ 'POST /api/auth/login': refuse(401, 'invalid credentials') });
  renderAt('/login', <AuthView />);
  await signIn();
  expect((await screen.findByRole('alert')).textContent).toBe('invalid credentials');
  expect(screen.queryByRole('button', { name: 'Send me a new link' })).toBeNull();
});

it('offers another link after creating an account', async () => {
  const server = fakeApi({ 'POST /api/auth/signup': { verificationRequired: true, email: 'host@example.test' }, [requestVerification]: { ok: true } });
  renderAt('/signup', <AuthView />);
  expect(screen.queryByLabelText(/^Password/)).toBeNull();
  await userEvent.type(screen.getByLabelText(/^Email/), 'host@example.test');
  await userEvent.click(screen.getByRole('button', { name: 'Create account' }));
  expect((await screen.findByText(/^Check host@example\.test for a link/)).textContent).toContain('asks for your name and a password');
  expect(server.sent('POST /api/auth/signup')).toEqual([{ email: 'host@example.test' }]);
  await userEvent.click(await screen.findByRole('button', { name: 'Send me a new link' }));
  await waitFor(() => expect(server.sent(requestVerification)).toEqual([{ email: 'host@example.test' }]));
});
