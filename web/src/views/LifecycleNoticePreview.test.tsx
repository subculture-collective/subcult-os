// @vitest-environment jsdom
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import type { LifecycleNoticeDTO, LifecycleNoticePreviewDTO } from '../domain';
import { fakeApi, pageText, refuse, renderAt } from '../test/dom';
import { LifecycleNoticePreview } from './LifecycleNoticePreview';

const path = '/api/events/one/lifecycle-intents/change';
const preview: LifecycleNoticePreviewDTO = {
  changeId: 'change', occurrenceId: 'listing', revision: 'revision', publicCid: '', audiences: ['ticket_holders', 'assigned_crew'],
  subject: 'Listing cancelled: <script>unsafe</script>', body: 'The listing was cancelled. This does not change your ticket.', previewHash: 'hash',
  recipients: [{ email: 'guest@example.test', sourceType: 'ticket', suppressed: false }, { email: 'crew@example.test', sourceType: 'crew_person', suppressed: true }],
};
const queued: LifecycleNoticeDTO = {
  id: 'notice', changeId: 'change', subject: 'Listing cancelled', body: 'Approved message', queuedAt: '2026-09-29T18:00:00Z',
  recipients: [{ email: 'guest@example.test', status: 'accepted', attempts: 1, feedback: 'unknown' }, { email: 'crew@example.test', status: 'quarantined', attempts: 2, feedback: 'unknown' }],
  reviews: [{ id: 'review', recordedAt: '2026-09-29T19:00:00Z', note: 'Check <provider> records first.', recipients: [{ email: 'guest@example.test', status: 'held', attempts: 0, feedback: 'unknown' }] }],
};

function open(replies: Record<string, unknown>, canApprove = true) {
  const onAuthorizationLoss = vi.fn();
  const server = fakeApi(replies);
  renderAt('/workspace/one/lifecycle-intents', <LifecycleNoticePreview eventId="one" changeId="change" canApprove={canApprove} onAuthorizationLoss={onAuthorizationLoss} />);
  return { server, onAuthorizationLoss };
}

describe('listing notice', () => {
  it('previews the exact message, then queues the reviewed one', async () => {
    const { server } = open({ [`POST ${path}/notice-preview`]: preview, [`POST ${path}/notice`]: queued });
    await userEvent.click(screen.getByRole('checkbox', { name: 'Assigned crew' }));
    await userEvent.click(screen.getByRole('button', { name: 'Preview listing notice' }));
    expect(await screen.findByText(preview.subject)).toBeTruthy();
    for (const shown of ['1 eligible · 1 suppressed', 'crew@example.test', 'suppressed; would be withheld', 'This does not change your ticket.', 'Messages remain held while sending is disabled']) expect(pageText()).toContain(shown);
    expect(document.querySelector('script')).toBeNull();
    expect(pageText()).not.toContain('Approve and send');
    expect(server.sent(`POST ${path}/notice-preview`)).toEqual([{ audiences: preview.audiences }]);

    await userEvent.click(screen.getByRole('button', { name: 'Approve and queue this notice' }));
    expect(await screen.findByText('Queued: Listing cancelled')).toBeTruthy();
    expect(server.sent(`POST ${path}/notice`)).toEqual([{ requestKey: expect.any(String), previewHash: 'hash', audiences: preview.audiences }]);
  });

  it('keeps outcomes readable after the decision is superseded, without another approval', async () => {
    open({ [`GET ${path}/notice`]: queued }, false);
    expect(pageText()).toContain('decision was superseded');
    await userEvent.click(screen.getByRole('button', { name: 'Check queued notice' }));
    await screen.findByText('Queued: Listing cancelled');
    for (const shown of ['Refresh delivery outcomes', 'Provider acceptance and delivery feedback are separate', 'quarantined', 'Owner review log', 'Check <provider> records first.', 'Outcomes when saved:', '1 held', 'does not send, retry, or mark a message delivered']) expect(pageText()).toContain(shown);
    expect(pageText()).not.toContain('Approve and queue');
    expect(pageText()).not.toContain('Preview listing notice');
  });

  it('drops the preview when access is lost', async () => {
    const { server, onAuthorizationLoss } = open({ [`POST ${path}/notice-preview`]: preview });
    await userEvent.click(screen.getByRole('button', { name: 'Preview listing notice' }));
    await screen.findByText(preview.subject);
    server.routes[`POST ${path}/notice`] = refuse(403, 'forbidden');
    await userEvent.click(screen.getByRole('button', { name: 'Approve and queue this notice' }));
    expect((await screen.findByRole('alert')).textContent).toBe('You do not have access to this.');
    expect(pageText()).not.toContain('guest@example.test');
    expect(onAuthorizationLoss).toHaveBeenCalledOnce();
  });
});
