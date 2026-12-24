export class ApiError extends Error {
  status: number;
  data: unknown;

  constructor(status: number, message: string, data: unknown) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.data = data;
  }
}

export const SIGN_IN_FIRST = 'Sign in to continue.';

// The server answers some refusals with one bare word. People get a sentence.
const REFUSALS: Record<string, string> = {
  forbidden: 'You do not have access to this.',
  unauthorized: SIGN_IN_FIRST,
};

function refused(status: number, data: { error?: unknown }) {
  const said = typeof data.error === 'string' ? data.error : `Request failed: ${status}`;
  return new ApiError(status, REFUSALS[said] ?? said, data);
}

let refreshPromise: Promise<boolean> | null = null;

async function request(path: string, options: RequestInit) {
  const headers = new Headers(options.headers);
  if (!headers.has('Content-Type') && !(options.body instanceof FormData)) headers.set('Content-Type', 'application/json');
  return fetch(path, { ...options, credentials: 'include', headers });
}

// The server revokes the whole session when a refresh token is used twice, and
// every tab holds the same one. So tabs take turns, and a tab whose request was
// sent before another tab's refresh finished uses that session instead.
const REFRESHED_AT = 'subcult.sessionRefreshedAt';

async function inTurn(run: () => Promise<boolean>): Promise<boolean> {
  // Browsers offer locks only on secure origins. Without them a tab runs at once.
  return globalThis.navigator?.locks ? navigator.locks.request('subcult.session-refresh', run) : run();
}

function refreshedSince(sentAt: number) {
  try {
    const refreshedAt = Number(localStorage.getItem(REFRESHED_AT));
    // A time in the future means the clock was set back; it says nothing.
    return refreshedAt >= sentAt && refreshedAt <= Date.now();
  } catch {
    return false;
  }
}

function noteRefresh() {
  try {
    localStorage.setItem(REFRESHED_AT, String(Date.now()));
  } catch {
    // Storage is off: another tab refreshes again with the new token.
  }
}

async function refreshSession(sentAt: number) {
  if (!refreshPromise) {
    refreshPromise = inTurn(async () => {
      if (refreshedSince(sentAt)) return true;
      const response = await request('/api/auth/refresh', { method: 'POST', body: '{}' });
      if (response.ok) noteRefresh();
      return response.ok;
    }).finally(() => {
      refreshPromise = null;
    });
  }
  return refreshPromise;
}

// Whether the server refused the last private request because nobody is signed in.
let signedOut = false;
const sessionWatchers = new Set<() => void>();

export function isSignedOut() {
  return signedOut;
}

export function watchSession(watcher: () => void) {
  sessionWatchers.add(watcher);
  return () => { sessionWatchers.delete(watcher); };
}

function noteSignedOut(refused: boolean) {
  if (refused === signedOut) return;
  signedOut = refused;
  sessionWatchers.forEach((watcher) => watcher());
}

/** Sends a request, and once more if its session had expired and could be refreshed. */
async function requestWithSession(path: string, options: RequestInit) {
  const sentAt = Date.now();
  let response = await request(path, options);
  if (path.startsWith('/api/auth/')) return response;
  if (response.status === 401 && await refreshSession(sentAt)) response = await request(path, options);
  // Public answers say nothing about the session.
  if (!path.startsWith('/api/public/')) noteSignedOut(response.status === 401);
  return response;
}

export async function api<T>(path: string, options: RequestInit = {}): Promise<T> {
  const response = await requestWithSession(path, options);

  const data = await response.json().catch(() => ({}));
  if (!response.ok) {
    throw refused(response.status, data);
  }

  return data as T;
}

// apiBlob keeps private downloads on the same credentialed, refreshable path
// as the JSON client. Callers must consume the blob promptly and must not
// retain an object URL after the user action finishes.
export async function apiBlob(path: string, options: RequestInit = {}): Promise<Blob> {
  const response = await requestWithSession(path, options);

  if (!response.ok) {
    const data = await response.json().catch(() => ({}));
    throw refused(response.status, data);
  }
  return response.blob();
}

export function postJSON<T>(path: string, body: unknown): Promise<T> {
  return api<T>(path, { method: 'POST', body: JSON.stringify(body) });
}

export function patchJSON<T>(path: string, body: unknown): Promise<T> {
  return api<T>(path, { method: 'PATCH', body: JSON.stringify(body) });
}

export function deleteJSON<T = void>(path: string): Promise<T> {
  return api<T>(path, { method: 'DELETE' });
}
