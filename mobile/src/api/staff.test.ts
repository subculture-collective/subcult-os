import { afterEach, describe, expect, it, vi } from 'vitest';

vi.mock('@/config/api', () => ({ apiUrl: (path: string) => path }));
vi.mock('@/modules/storage/persistedStore', () => ({
  loadPersistedValue: async () => null,
  savePersistedValue: async () => {},
  removePersistedValue: async () => {},
}));

import { updateEvent, type EventWritePayload } from './staff';

const form = { title: 'Basement Show' } as EventWritePayload;

function serve(refusal: string) {
  const calls: string[] = [];
  vi.stubGlobal('fetch', async (path: string, options: RequestInit = {}) => {
    calls.push(`${options.method ?? 'GET'} ${path}`);
    return options.method === 'PATCH' ? Response.json({ error: refusal }, { status: 400 }) : Response.json({ id: 'event-1', title: 'Basement Show' });
  });
  return calls;
}

describe('updateEvent', () => {
  afterEach(() => vi.unstubAllGlobals());

  it('answers with the event when nothing changed, so a picture or publishing can follow', async () => {
    const calls = serve('no changes provided');
    await expect(updateEvent('event-1', form)).resolves.toMatchObject({ id: 'event-1' });
    expect(calls).toEqual(['PATCH /api/events/event-1', 'GET /api/events/event-1']);
  });

  it('reports every other refusal', async () => {
    const calls = serve('ticket price is too high');
    await expect(updateEvent('event-1', form)).rejects.toThrow('ticket price is too high');
    expect(calls).toEqual(['PATCH /api/events/event-1']);
  });
});
