import { cleanup, configure, render } from '@testing-library/react';
import type { ReactElement } from 'react';
import { afterEach, beforeEach, vi } from 'vitest';

// Helpers for tests that run a view in a DOM with a fake server. Such a test
// file starts with the comment: @vitest-environment jsdom

// The first render of a whole view can take over a second on a busy machine.
configure({ asyncUtilTimeout: 3000 });

// React only logs that two siblings share a key, and then mixes up their state.
beforeEach(() => {
  const log = console.error;
  vi.spyOn(console, 'error').mockImplementation((...words: unknown[]) => {
    if (String(words[0]).includes('two children with the same key')) throw new Error(`Two siblings share the key ${String(words[1])}`);
    log(...words);
  });
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

export function renderAt(url: string, element: ReactElement) {
  window.history.replaceState(null, '', url);
  return render(element);
}

class Refusal {
  constructor(readonly status: number, readonly error: string, readonly details: object) {}
}

/** A fake API reply with an error status, and any other fields it carries. */
export function refuse(status: number, error: string, details: object = {}) {
  return new Refusal(status, error, details);
}

/** All the text on the page. */
export function pageText() {
  return document.body.textContent ?? '';
}

/** A reply the test sends when it chooses to. */
export function heldReply<T>() {
  let send: (reply: T | Refusal) => void = () => undefined;
  const reply = new Promise<T | Refusal>((resolve) => { send = resolve; });
  return { reply: () => reply, send };
}

/**
 * Answers fetch from a table of "METHOD /path" to a JSON reply, or to a
 * function from the request body to one. Any other request gets a 404. The
 * table can change during a test.
 */
export function fakeApi(routes: Record<string, unknown>) {
  const calls: Array<{ route: string; body: unknown }> = [];
  vi.stubGlobal('fetch', async (path: string, options: RequestInit = {}) => {
    const route = `${options.method ?? 'GET'} ${path}`;
    const body = typeof options.body === 'string' ? JSON.parse(options.body) as unknown : options.body;
    calls.push({ route, body });
    const entry = route in routes ? routes[route] : refuse(404, 'not found');
    const reply = typeof entry === 'function' ? await (entry as (body: unknown) => unknown)(body) : entry;
    return reply instanceof Refusal ? Response.json({ ...reply.details, error: reply.error }, { status: reply.status }) : Response.json(reply);
  });
  return {
    routes,
    /** The bodies sent to one route, in order. */
    sent: (route: string) => calls.filter((call) => call.route === route).map((call) => call.body),
  };
}
