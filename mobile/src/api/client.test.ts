import { beforeEach, describe, expect, it, vi } from 'vitest';

const stored = new Map<string, string>();

vi.mock('@/config/api', () => ({ apiUrl: (path: string) => path }));
vi.mock('@/modules/storage/persistedStore', () => ({
  loadPersistedValue: async (key: string) => stored.get(key) ?? null,
  savePersistedValue: async (key: string, value: string) => { stored.set(key, value); },
  removePersistedValue: async (key: string) => { stored.delete(key); },
}));

const accessKey = 'subcult_os_access_token';
const refreshKey = 'subcult_os_refresh_token';

// The server accepts only the access token that a successful refresh returns.
function serve(refresh: () => Response | Promise<Response>) {
  const calls: string[] = [];
  vi.stubGlobal('fetch', async (path: string, options: RequestInit) => {
    calls.push(path);
    if (path === '/api/mobile/auth/refresh') return refresh();
    const access = new Headers(options.headers).get('X-Subcult-Access-Token');
    return access === 'new-access' ? Response.json({ ok: true }) : Response.json({ error: 'unauthorized' }, { status: 401 });
  });
  return calls;
}

const renewed = () => Response.json({ ok: true }, { headers: { 'X-Subcult-Access-Token': 'new-access', 'X-Subcult-Refresh-Token': 'new-refresh' } });

describe('session refresh', () => {
  let api: typeof import('./client').api;

  beforeEach(async () => {
    stored.clear();
    stored.set(accessKey, 'old-access');
    stored.set(refreshKey, 'old-refresh');
    vi.resetModules();
    ({ api } = await import('./client'));
  });

  it.each([500, 503, 429])('keeps the session when refresh answers %i, then recovers', async (status) => {
    serve(() => Response.json({ error: 'try later' }, { status }));
    await expect(api('/api/me')).rejects.toMatchObject({ status, message: 'try later' });
    expect(stored.get(refreshKey)).toBe('old-refresh');

    serve(renewed);
    await expect(api('/api/me')).resolves.toEqual({ ok: true });
    expect(stored.get(refreshKey)).toBe('new-refresh');
  });

  it('keeps the session when the network fails', async () => {
    serve(() => { throw new TypeError('Network request failed'); });
    await expect(api('/api/me')).rejects.toThrow('Subcult OS did not answer.');
    expect(stored.get(refreshKey)).toBe('old-refresh');
  });

  it('says a refusal of one bare word in a sentence', async () => {
    vi.stubGlobal('fetch', async () => Response.json({ error: 'forbidden' }, { status: 403 }));
    await expect(api('/api/events/foreign')).rejects.toMatchObject({ status: 403, message: 'You do not have access to this.' });
  });

  it('gives up when no answer comes', async () => {
    vi.useFakeTimers();
    try {
      vi.stubGlobal('fetch', (_path: string, options: RequestInit) => new Promise((_resolve, reject) => {
        options.signal?.addEventListener('abort', () => reject(new Error('Aborted')));
      }));
      const asked = expect(api('/api/me')).rejects.toThrow('Subcult OS did not answer.');
      await vi.advanceTimersByTimeAsync(20_000);
      await asked;
      expect(stored.get(refreshKey)).toBe('old-refresh');
    } finally {
      vi.useRealTimers();
    }
  });

  it('clears the session when the refresh token is refused', async () => {
    serve(() => Response.json({ error: 'unauthorized' }, { status: 401 }));
    await expect(api('/api/me')).rejects.toMatchObject({ status: 401 });
    expect(stored.has(accessKey)).toBe(false);
    expect(stored.has(refreshKey)).toBe(false);
  });

  it('gives every waiting request the same temporary error', async () => {
    let release = () => {};
    const held = new Promise<void>((resolve) => { release = resolve; });
    const calls = serve(async () => { await held; return Response.json({}, { status: 503 }); });
    const results = Promise.allSettled([api('/api/me'), api('/api/events'), api('/api/workspaces')]);
    await vi.waitFor(() => expect(calls).toHaveLength(4));
    release();
    for (const result of await results) expect(result).toMatchObject({ status: 'rejected', reason: { status: 503 } });
    expect(calls.filter((path) => path.endsWith('/refresh'))).toHaveLength(1);
    expect(stored.get(refreshKey)).toBe('old-refresh');
  });
});
