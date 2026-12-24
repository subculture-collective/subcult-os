import { useEffect, useRef, useState } from 'react';
import { ApiError } from '../../api';

/** Where a panel shows its messages: the notices at the top of the page. */
export type PageNotices = {
  setError: (text: string | null) => void;
  setMessage: (text: string | null) => void;
};

type PanelOptions<T> = {
  /** Resolves to null when there is nothing to show. */
  load: () => Promise<T | null>;
  /** Shown when loading fails without a server message. */
  loadError: string;
  notices: PageNotices;
};

type Change<R> = {
  request: () => Promise<R>;
  /** Runs only if the panel is still on the page. */
  done?: (result: R) => void;
  /** Says what changed, for people who cannot see it. The panel shows the change itself. */
  success?: (result: R) => string;
  /** Shown when the request fails without a server message. */
  error: string;
};

function errorText(caught: unknown, fallback: string) {
  return caught instanceof Error ? caught.message : fallback;
}

function isRefused(caught: unknown) {
  return caught instanceof ApiError && caught.status === 403;
}

/**
 * Loads one panel's data and runs its changes. Give the panel a key of the
 * event or workspace it shows, such as `staffing:<event id>`: a new key starts
 * over, and a reply for the old one is dropped. Two panels side by side must not
 * share a key. If the server refuses the data, or refuses a change and then
 * the data, the panel keeps none of it and `denied` is true.
 */
export function usePanel<T>({ load, loadError, notices }: PanelOptions<T>) {
  const [data, setData] = useState<T | null>(null);
  const [denied, setDenied] = useState(false);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState<string | null>(null);
  // Counts loads and data changes, so a slow load cannot replace newer data.
  // It is read and written outside rendering: a click can come before one.
  const version = useRef(0);
  const loads = useRef(0);
  const live = useRef(false);
  const busyNow = useRef(false);

  function update(next: (current: T | null) => T | null) {
    version.current += 1;
    setData(next);
  }

  async function reload() {
    const run = ++version.current;
    const thisLoad = ++loads.current;
    const current = () => live.current && run === version.current;
    setData(null);
    setLoading(true);
    try {
      const loaded = await load();
      if (!current()) return;
      setData(loaded);
      setDenied(false);
    } catch (caught) {
      if (!current()) return;
      if (isRefused(caught)) setDenied(true);
      else notices.setError(errorText(caught, loadError));
    } finally {
      if (live.current && thisLoad === loads.current) setLoading(false);
    }
  }

  useEffect(() => {
    live.current = true;
    void reload();
    return () => { live.current = false; };
    // The panel's key decides what it shows, so this runs once per key.
  }, []);

  /** Runs one change at a time. `name` is in `busy` until it ends. */
  async function change<R>(name: string, { request, done, success, error }: Change<R>) {
    if (busyNow.current) return;
    busyNow.current = true;
    setBusy(name);
    notices.setMessage(null);
    notices.setError(null);
    try {
      const result = await request();
      if (!live.current) return;
      done?.(result);
      if (success) notices.setMessage(success(result));
    } catch (caught) {
      if (!live.current) return;
      notices.setError(errorText(caught, error));
      if (isRefused(caught)) void reload();
    } finally {
      busyNow.current = false;
      if (live.current) setBusy(null);
    }
  }

  return { data, setData: update, denied, loading, busy, change, reload };
}
