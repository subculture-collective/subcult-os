import { useState } from 'react';
import type { FormEvent } from 'react';
import { postJSON } from '../api';
import { publicCardClass, publicMutedTextClass, publicSecondaryButtonClass } from '../modules/publicUi/publicUi';
import { Notice } from '../ui/Notice';

/** Sends a guest the tickets they already have, so that they do not take or buy another. */
export function LostTicketForm({ slug }: { slug: string }) {
  const [email, setEmail] = useState('');
  const [sending, setSending] = useState(false);
  const [askedFor, setAskedFor] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const address = email.trim();
    setError(null);
    setAskedFor(null);
    setSending(true);
    try {
      await postJSON<{ ok: boolean }>(`/api/public/events/${slug}/ticket-emails`, { email: address });
      setAskedFor(address);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : 'Unable to send your ticket');
    } finally {
      setSending(false);
    }
  }

  return (
    <details className={publicCardClass}>
      <summary className="cursor-pointer font-bold text-fg-primary">Lost your ticket?</summary>
      <form className="mt-3 space-y-4" onSubmit={submit}>
        <p className={`leading-6 ${publicMutedTextClass}`}>We can send it again to the email address you used. You do not need a new ticket.</p>
        <label className="block space-y-2 text-sm font-semibold text-fg-primary">
          <span>The email address you used</span>
          <input className="field py-3" type="email" autoComplete="email" required value={email} onChange={(event) => setEmail(event.target.value)} />
        </label>
        <button className={`w-full ${publicSecondaryButtonClass}`} type="submit" disabled={sending}>{sending ? 'Sending…' : 'Email my ticket again'}</button>
        {error ? <Notice tone="danger">{error}</Notice> : null}
        {askedFor ? <Notice tone="success">If {askedFor} has a ticket for this show, it is on its way. If it has not arrived in a few minutes, look in your spam folder or try the other addresses you use. We send at most one email a minute.</Notice> : null}
      </form>
    </details>
  );
}
