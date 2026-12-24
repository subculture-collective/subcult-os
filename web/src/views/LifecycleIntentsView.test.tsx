// @vitest-environment jsdom
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import type { LifecycleIntentDTO } from '../domain';
import { fakeApi, pageText, refuse, renderAt } from '../test/dom';
import { publishedEvent } from '../test/eventEditorApi';
import { LifecycleIntentsView } from './LifecycleIntentsView';

const intent: LifecycleIntentDTO = {
  id: 'intent-1', workspaceId: 'workspace-1', eventId: 'event-1', occurrenceId: 'occurrence-1', kind: 'cancellation', reason: 'private reason that must be cleared',
  targetRevision: '2026-06-13T20:00:00Z', status: 'approved', approvedByPersonId: 'person-1', expectedPublicCid: '', createdAt: '2026-06-13T20:00:00Z', actions: [],
};

describe('lifecycle worklist', () => {
  it('clears private decisions when a refresh is refused', async () => {
    const server = fakeApi({
      'GET /api/workspaces/workspace-1/events': [publishedEvent],
      'GET /api/events/event-1/occurrences': [],
      'GET /api/events/event-1/lifecycle-intents': [intent],
    });
    renderAt('/workspace/workspace-1/lifecycle-intents', <LifecycleIntentsView workspaceId="workspace-1" />);
    await userEvent.selectOptions(await screen.findByLabelText('Event'), await screen.findByRole('option', { name: /Night Market/ }));
    expect(await screen.findByText(new RegExp(intent.reason))).toBeTruthy();
    server.routes['GET /api/events/event-1/lifecycle-intents'] = refuse(403, 'forbidden');
    await userEvent.click(screen.getByRole('button', { name: 'Refresh worklist' }));
    expect(await screen.findByText('You do not have access to this.')).toBeTruthy();
    expect(pageText()).not.toContain(intent.reason);
    expect(screen.queryByRole('option', { name: /Night Market/ })).toBeNull();
  });
});
