// @vitest-environment jsdom
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { fakeApi, heldReply, pageText, refuse, renderAt } from '../test/dom';
import { IdentityActionView } from './IdentityActionView';

const verify = 'POST /api/auth/verify-email';
const requestRecovery = 'POST /api/auth/recovery/request';
const requestVerification = 'POST /api/auth/request-verification';

describe('email verification', () => {
  const choosePassword = () => userEvent.type(screen.getByLabelText(/^Password/), 'my-own-password');

  it('waits for a click, sends the token once and leaves its address on success', async () => {
    const held = heldReply();
    const server = fakeApi({ [verify]: held.reply });
    renderAt('/verify-email?token=test-one-use', <IdentityActionView action="verify" />);
    const replace = vi.fn();
    vi.stubGlobal('location', { search: '?token=test-one-use', replace });
    await userEvent.type(screen.getByLabelText('Your name'), ' Ama ');
    await choosePassword();
    expect(server.sent(verify)).toHaveLength(0);
    const form = document.querySelector('form');
    form?.requestSubmit();
    form?.requestSubmit();
    await waitFor(() => expect(server.sent(verify)).toEqual([{ token: 'test-one-use', password: 'my-own-password', displayName: 'Ama' }]));
    expect(replace).not.toHaveBeenCalled();
    held.send({});
    await waitFor(() => expect(replace).toHaveBeenCalledExactlyOnceWith('/workspace'));
    expect(server.sent(verify)).toHaveLength(1);
  });

  it('asks for no password when the token is missing', async () => {
    fakeApi({});
    renderAt('/verify-email', <IdentityActionView action="verify" />);
    expect(screen.getByRole('alert').textContent).toBe('This verification link is missing its token.');
    expect(screen.queryByRole('button', { name: 'Verify email and sign in' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Send me a new link' })).toBeTruthy();
  });

  it('keeps the link when the password is too short', async () => {
    const server = fakeApi({});
    renderAt('/verify-email?token=good', <IdentityActionView action="verify" />);
    await userEvent.type(screen.getByLabelText(/^Password/), 'short');
    await userEvent.click(screen.getByRole('button', { name: 'Verify email and sign in' }));
    expect((await screen.findByRole('alert')).textContent).toBe('Password must be at least 8 characters.');
    expect(server.sent(verify)).toHaveLength(0);
  });

  it('offers a new link when the old one has expired', async () => {
    const server = fakeApi({ [verify]: refuse(401, 'invalid or expired verification'), [requestVerification]: { ok: true } });
    renderAt('/verify-email?token=old', <IdentityActionView action="verify" />);
    await choosePassword();
    await userEvent.click(screen.getByRole('button', { name: 'Verify email and sign in' }));
    expect((await screen.findByRole('alert')).textContent).toBe('This link has expired or was already used.');
    expect(screen.queryByRole('button', { name: 'Verify email and sign in' })).toBeNull();
    await userEvent.type(screen.getByLabelText('Email address'), 'guest@example.test');
    await userEvent.click(screen.getByRole('button', { name: 'Send me a new link' }));
    expect((await screen.findByRole('status')).textContent).toMatch(/^If guest@example\.test still needs verifying, .*Email delivery is not confirmed\.$/);
    expect(server.sent(requestVerification)).toEqual([{ email: 'guest@example.test' }]);
  });

  it('keeps the link usable when the server is down', async () => {
    fakeApi({ [verify]: refuse(500, 'could not start transaction') });
    renderAt('/verify-email?token=good', <IdentityActionView action="verify" />);
    await choosePassword();
    await userEvent.click(screen.getByRole('button', { name: 'Verify email and sign in' }));
    expect((await screen.findByRole('alert')).textContent).toBe('could not start transaction');
    expect(screen.getByRole('button', { name: 'Verify email and sign in' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Send me a new link' })).toBeNull();
  });
});

describe('account recovery', () => {
  async function request() {
    renderAt('/recover', <IdentityActionView action="request-recovery" />);
    await userEvent.type(screen.getByLabelText('Email address'), 'guest@example.test');
    await userEvent.click(screen.getByRole('button', { name: 'Continue' }));
  }

  it('does not say whether the account exists or the email was delivered', async () => {
    const server = fakeApi({ [requestRecovery]: { ok: true } });
    await request();
    expect((await screen.findByRole('status')).textContent).toBe('If that address belongs to a verified account, check its email for a recovery link. Email delivery is not confirmed.');
    expect(server.sent(requestRecovery)).toEqual([{ email: 'guest@example.test' }]);
  });

  it('shows a refused request without a receipt', async () => {
    fakeApi({ [requestRecovery]: refuse(500, 'Unable to request recovery') });
    await request();
    expect((await screen.findByRole('alert')).textContent).toBe('Unable to request recovery');
    expect(pageText()).not.toContain('check its email');
  });

  it('labels the new password', () => {
    renderAt('/recover-password?token=one', <IdentityActionView action="complete-recovery" />);
    expect(screen.getByLabelText('New password')).toBeTruthy();
  });
});
