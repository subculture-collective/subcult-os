import { useState } from 'react';
import type { FormEvent } from 'react';
import { postJSON } from '../api';
import { Button } from '../ui/Button';
import { Notice } from '../ui/Notice';

/** Asks for a new verification email. Without a known address, the person types it. */
export function VerificationLinkRequest({ email: knownEmail }: { email?: string }) {
  const [typedEmail, setTypedEmail] = useState('');
  const [sending, setSending] = useState(false);
  const [askedFor, setAskedFor] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const email = (knownEmail ?? typedEmail).trim();
    setError(null);
    setAskedFor(null);
    setSending(true);
    try {
      await postJSON<{ ok: boolean }>('/api/auth/request-verification', { email });
      setAskedFor(email);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : 'Unable to ask for a new link');
    } finally {
      setSending(false);
    }
  }

  return (
    <form className="mt-4 space-y-4" onSubmit={submit}>
      {knownEmail === undefined ? (
        <input className="field py-3" type="email" aria-label="Email address" autoComplete="email" required value={typedEmail} onChange={(event) => setTypedEmail(event.target.value)} placeholder="Email address" />
      ) : null}
      <Button className="w-full" variant="secondary" type="submit" busy={sending}>{sending ? 'Working…' : 'Send me a new link'}</Button>
      {error ? <Notice tone="danger">{error}</Notice> : null}
      {askedFor ? <Notice tone="success">If {askedFor} still needs verifying, check its email for the newest link. Links work for 30 minutes, and we send at most one a minute. Email delivery is not confirmed.</Notice> : null}
    </form>
  );
}
