// @vitest-environment jsdom
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

type Api = typeof import('./api');

// Each load of the module stands for a tab: its own memory, with the lock and
// the storage that tabs of one site share.
async function openTab(): Promise<Api> {
  vi.resetModules();
  return import('./api');
}

/** Runs one holder of the lock at a time, as a browser does. */
function sharedLock() {
  let last: Promise<unknown> = Promise.resolve();
  return {
    request: (_name: string, run: () => Promise<unknown>) => {
      const turn = last.then(run, run);
      last = turn.catch(() => undefined);
      return turn;
    },
  };
}

/** A server that rotates the shared cookie and ends the session on a second use of a token. */
function sessionServer() {
  const server = { cookie: 1, current: 1, expired: true, revoked: false, refreshes: 0 };
  vi.stubGlobal('fetch', async (path: string) => {
    const sent = server.cookie;
    await new Promise((resolve) => setTimeout(resolve, 5));
    if (path === '/api/auth/refresh') {
      server.refreshes += 1;
      if (sent !== server.current) server.revoked = true;
      if (server.revoked) return Response.json({ error: 'unauthorized' }, { status: 401 });
      server.current += 1;
      server.expired = false;
      await new Promise((resolve) => setTimeout(resolve, 5));
      server.cookie = server.current;
      return Response.json({ ok: true });
    }
    const signedIn = !server.revoked && !server.expired && sent === server.current;
    return signedIn ? Response.json({ id: 'person-1' }) : Response.json({ error: 'unauthorized' }, { status: 401 });
  });
  return server;
}

beforeEach(() => {
  localStorage.clear();
  Object.defineProperty(navigator, 'locks', { configurable: true, value: sharedLock() });
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  Reflect.deleteProperty(navigator, 'locks');
});

it('refreshes once when the session expires in two tabs together', async () => {
  const server = sessionServer();
  const [first, second] = [await openTab(), await openTab()];
  await expect(Promise.all([first.api('/api/me'), second.api('/api/me')])).resolves.toEqual([{ id: 'person-1' }, { id: 'person-1' }]);
  expect(server.refreshes).toBe(1);
});

it('refreshes again when the session expires later', async () => {
  const server = sessionServer();
  const tab = await openTab();
  await tab.api('/api/me');
  await new Promise((resolve) => setTimeout(resolve, 5));
  server.expired = true;
  await expect(tab.api('/api/me')).resolves.toEqual({ id: 'person-1' });
  expect(server.refreshes).toBe(2);
});

it('ignores a refresh time from the future', async () => {
  localStorage.setItem('subcult.sessionRefreshedAt', String(Date.now() + 60_000));
  const server = sessionServer();
  const tab = await openTab();
  await expect(tab.api('/api/me')).resolves.toEqual({ id: 'person-1' });
  expect(server.refreshes).toBe(1);
});

it('keeps the session when storage is blocked, at the cost of a second refresh', async () => {
  const server = sessionServer();
  vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => { throw new Error('blocked'); });
  vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new Error('blocked'); });
  const [first, second] = [await openTab(), await openTab()];
  await Promise.allSettled([first.api('/api/me'), second.api('/api/me')]);
  expect(server.revoked).toBe(false);
  expect(server.refreshes).toBe(2);
});

it('still refreshes where the browser offers no locks', async () => {
  Reflect.deleteProperty(navigator, 'locks');
  const server = sessionServer();
  const tab = await openTab();
  await expect(tab.api('/api/me')).resolves.toEqual({ id: 'person-1' });
  expect(server.refreshes).toBe(1);
});
