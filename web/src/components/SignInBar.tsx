import { useSyncExternalStore } from 'react';
import { isSignedOut, watchSession } from '../api';

/**
 * For pages that need an account. It shows when the server refused a request because nobody
 * is signed in, and signing in leads back to the same page.
 */
export function SignInBar({ className = '' }: { className?: string }) {
  const signedOut = useSyncExternalStore(watchSession, isSignedOut, () => false);
  if (!signedOut) return null;
  const here = `${window.location.pathname}${window.location.search}${window.location.hash}`;
  return (
    <div role="alert" className={`action-notice notice-warning sticky top-3 z-20 flex flex-wrap items-center justify-between gap-x-4 gap-y-2 rounded-control border px-4 py-2 text-sm leading-6 ${className}`}>
      <p>You are signed out. Sign in and you come back to this page.</p>
      <a className="btn-secondary px-4" href={`/login?next=${encodeURIComponent(here)}`}>Sign in</a>
    </div>
  );
}
