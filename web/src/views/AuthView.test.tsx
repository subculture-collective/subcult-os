// @vitest-environment jsdom
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it, vi } from 'vitest';
import { fakeApi, renderAt } from '../test/dom';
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
