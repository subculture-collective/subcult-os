import { absorbSessionHeaders, clearSession, loadRefreshHeaders, loadSessionHeaders } from '@/auth/sessionAdapter';
import { apiUrl } from '@/config/api';

export { getSessionDebugState } from '@/auth/sessionAdapter';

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

let refreshPromise: Promise<boolean> | null = null;

// A phone gives up on a lost connection by itself late or never. A picture may take longer.
const answerTimeout = 20_000;
const uploadTimeout = 120_000;

async function request(path: string, options: RequestInit, refresh = false) {
  const headers = new Headers(options.headers);
  const hasFormDataBody = typeof FormData !== 'undefined' && options.body instanceof FormData;
  if (!hasFormDataBody && !headers.has('Content-Type')) headers.set('Content-Type', 'application/json');
  const sessionHeaders = refresh ? await loadRefreshHeaders() : await loadSessionHeaders();
  for (const [key, value] of Object.entries(sessionHeaders)) if (!headers.has(key)) headers.set(key, value);

  const waiting = new AbortController();
  const timer = setTimeout(() => waiting.abort(), hasFormDataBody ? uploadTimeout : answerTimeout);
  try {
    const response = await fetch(apiUrl(path), { ...options, headers, signal: waiting.signal });
    await absorbSessionHeaders(response.headers);
    return response;
  } catch {
    throw new Error('Subcult OS did not answer. Check your connection.');
  } finally {
    clearTimeout(timer);
  }
}

// The server answers some refusals with one bare word. People get a sentence.
const refusals: Record<string, string> = {
  forbidden: 'You do not have access to this.',
  unauthorized: 'Sign in to continue.',
};

function errorFrom(response: Response, data: { error?: unknown } | null) {
  const message = typeof data?.error === 'string' ? data.error : `Request failed: ${response.status}`;
  return new ApiError(response.status, refusals[message] ?? message, data);
}

// refreshSession returns false once the server says the refresh token is no
// longer valid. Any other failure is temporary: it throws and keeps the stored
// session, so the next request can try again.
async function refreshSession() {
  if (!refreshPromise) {
    refreshPromise = (async () => {
      const response = await request('/api/mobile/auth/refresh', { method: 'POST', body: '{}' }, true);
      if (response.ok) return true;
      if (response.status !== 401) throw errorFrom(response, await response.json().catch(() => null));
      await clearSession();
      return false;
    })().finally(() => {
      refreshPromise = null;
    });
  }
  return refreshPromise;
}

export async function api<T>(path: string, options: RequestInit = {}): Promise<T> {
  let response = await request(path, options);
  if (response.status === 401 && !path.startsWith('/api/mobile/auth/') && await refreshSession()) response = await request(path, options);

  const data = await response.json().catch(() => ({}));
  if (!response.ok) throw errorFrom(response, data);
  return data as T;
}

export function postJSON<T>(path: string, body: unknown): Promise<T> {
  return api<T>(path, { method: 'POST', body: JSON.stringify(body) });
}

export function patchJSON<T>(path: string, body: unknown): Promise<T> {
  return api<T>(path, { method: 'PATCH', body: JSON.stringify(body) });
}

export function postForm<T>(path: string, body: FormData): Promise<T> {
  return api<T>(path, { method: 'POST', body });
}
