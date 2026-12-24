import { afterEach, describe, expect, it, vi } from 'vitest';

import { api, apiBlob } from './api';

afterEach(() => vi.unstubAllGlobals());

describe('api session refresh', () => {

  it('refreshes an expired operator mutation and retries the same payload once', async () => {
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(new Response('{"error":"unauthorized"}', { status: 401 }))
      .mockResolvedValueOnce(new Response('{}', { status: 200 }))
      .mockResolvedValueOnce(new Response('{"title":"Updated"}', { status: 200 }));
    vi.stubGlobal('fetch', fetchMock);
    const options = { method: 'PATCH', body: '{"title":"Updated"}' };
    await expect(api('/api/events/test-event', options)).resolves.toEqual({ title: 'Updated' });
    expect(fetchMock).toHaveBeenCalledTimes(3);
    expect(fetchMock.mock.calls[0]?.[1]).toEqual(fetchMock.mock.calls[2]?.[1]);
  });

  it('does not refresh or retry a real permission denial', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{"error":"forbidden"}', { status: 403 }));
    vi.stubGlobal('fetch', fetchMock);
    await expect(api('/api/events/foreign')).rejects.toMatchObject({ status: 403, message: 'You do not have access to this.' });
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });
  it('rotates an expired browser session once and retries the request', async () => {
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(new Response(JSON.stringify({ error: 'unauthorized' }), { status: 401 }))
      .mockResolvedValueOnce(new Response(JSON.stringify({ ok: true }), { status: 200 }))
      .mockResolvedValueOnce(new Response(JSON.stringify({ id: 'person-1' }), { status: 200 }));
    vi.stubGlobal('fetch', fetchMock);

    await expect(api<{ id: string }>('/api/me')).resolves.toEqual({ id: 'person-1' });
    expect(fetchMock).toHaveBeenCalledTimes(3);
    expect(fetchMock.mock.calls[1]?.[0]).toBe('/api/auth/refresh');
    expect(fetchMock.mock.calls[2]?.[0]).toBe('/api/me');
  });

  it('does not recurse when refresh is unauthorized', async () => {
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(new Response(JSON.stringify({ error: 'unauthorized' }), { status: 401 }))
      .mockResolvedValueOnce(new Response(JSON.stringify({ error: 'unauthorized' }), { status: 401 }));
    vi.stubGlobal('fetch', fetchMock);

    await expect(api('/api/me')).rejects.toMatchObject({ status: 401 });
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it('does not refresh in response to rejected credentials', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ error: 'invalid credentials' }), { status: 401 }),
    );
    vi.stubGlobal('fetch', fetchMock);

    await expect(api('/api/auth/login', { method: 'POST', body: '{}' })).rejects.toMatchObject({ status: 401 });
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it('refreshes an expired private download before returning its blob', async () => {
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(new Response(JSON.stringify({ error: 'unauthorized' }), { status: 401 }))
      .mockResolvedValueOnce(new Response('{}', { status: 200 }))
      .mockResolvedValueOnce(new Response('csv,data\n', { status: 200, headers: { 'Content-Type': 'text/csv' } }));
    vi.stubGlobal('fetch', fetchMock);

    const blob = await apiBlob('/api/events/event-1/exports/settlement.csv', { headers: { Accept: 'text/csv' } });

    await expect(blob.text()).resolves.toBe('csv,data\n');
    expect(fetchMock).toHaveBeenCalledTimes(3);
    expect(fetchMock.mock.calls[0]?.[1]).toMatchObject({ credentials: 'include' });
    expect(fetchMock.mock.calls[2]?.[0]).toBe('/api/events/event-1/exports/settlement.csv');
  });

  it('returns a permission denial from a private download without retrying it', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(JSON.stringify({ error: 'forbidden' }), { status: 403 }));
    vi.stubGlobal('fetch', fetchMock);

    await expect(apiBlob('/api/events/event-1/exports/settlement.csv')).rejects.toMatchObject({ status: 403, message: 'You do not have access to this.' });
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });
});


it('lets the browser set multipart boundaries for private stage plots, including after refresh', async () => {
  const fetchMock = vi.fn()
    .mockResolvedValueOnce(new Response('{"error":"unauthorized"}', { status: 401 }))
    .mockResolvedValueOnce(new Response('{}', { status: 200 }))
    .mockResolvedValueOnce(new Response('{"version":2}', { status: 200 }));
  vi.stubGlobal('fetch', fetchMock);
  const body = new FormData(); body.set('expectedVersion', '1'); body.set('image', new Blob(['image'], { type: 'image/png' }), 'plot.png');
  await expect(api('/api/events/e/tech-sheets/a/stage-plot', { method: 'POST', body })).resolves.toEqual({ version: 2 });
  for (const index of [0, 2]) {
    expect(fetchMock.mock.calls[index]?.[1].body).toBe(body);
    expect(fetchMock.mock.calls[index]?.[1].headers.has('Content-Type')).toBe(false);
    expect(fetchMock.mock.calls[index]?.[1].credentials).toBe('include');
  }
});
