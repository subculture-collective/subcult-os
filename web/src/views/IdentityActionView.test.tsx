// @vitest-environment jsdom
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { fakeApi, heldReply, pageText, refuse, renderAt } from '../test/dom';
import { IdentityActionView } from './IdentityActionView';

const verify = 'POST /api/auth/verify-email';
const requestRecovery = 'POST /api/auth/recovery/request';

describe('email verification', () => {
  it('waits for a click, sends the token once and leaves its address on success', async () => {
    const held = heldReply();
    const server = fakeApi({ [verify]: held.reply });
    renderAt('/verify-email?token=test-one-use', <IdentityActionView action="verify" />);
    const replace = vi.fn();
    vi.stubGlobal('location', { search: '?token=test-one-use', replace });
    expect(server.sent(verify)).toHaveLength(0);
    const form = document.querySelector('form');
    form?.requestSubmit();
    form?.requestSubmit();
    await waitFor(() => expect(server.sent(verify)).toEqual([{ token: 'test-one-use' }]));
    expect(replace).not.toHaveBeenCalled();
    held.send({});
    await waitFor(() => expect(replace).toHaveBeenCalledExactlyOnceWith('/workspace'));
    expect(server.sent(verify)).toHaveLength(1);
  });

  it('does not send a missing token', async () => {
    const server = fakeApi({});
    renderAt('/verify-email', <IdentityActionView action="verify" />);
    await userEvent.click(screen.getByRole('button', { name: 'Verify email and sign in' }));
    expect((await screen.findByRole('alert')).textContent).toBe('This verification link is missing its token.');
    expect(server.sent(verify)).toHaveLength(0);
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
