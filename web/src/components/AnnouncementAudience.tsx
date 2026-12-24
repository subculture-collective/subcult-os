import { useState } from 'react';
import type { FormEvent } from 'react';
import { postJSON } from '../api';
import type { ConsentGrantDTO } from '../domain';
import { formatShowTime } from '../modules/showTime/showTime';
import { Button } from '../ui/Button';
import { ConfirmAction } from '../ui/ConfirmAction';

// Names the words that a person agrees to: those of the confirmation email and its page.
const disclosureVersion = 'subcult-os-confirmation-2026-12';

interface AnnouncementAudienceProps {
  /** The address of the workspace in the API. */
  path: string;
  grants: ConsentGrantDTO[];
  busy: boolean;
  run: (write: () => Promise<unknown>, done: string) => Promise<boolean>;
}

/** Who gets announcements by email. A person is on the list only after confirming it by email. */
export function AnnouncementAudience({ path, grants, busy, run }: AnnouncementAudienceProps) {
  const [address, setAddress] = useState('');
  const active = grants.filter((grant) => !grant.withdrawnAt);
  const confirmed = active.filter((grant) => grant.verifiedAt);
  const waiting = active.filter((grant) => !grant.verifiedAt);
  const listed = new Set(active.map((grant) => grant.recipientAddress));
  const stopped = grants.filter((grant, index) => !listed.has(grant.recipientAddress) && grants.findIndex((other) => other.recipientAddress === grant.recipientAddress) === index);

  async function ask(event: FormEvent) {
    event.preventDefault();
    const recipientAddress = address.trim();
    const asked = await run(() => postJSON(`${path}/consent-grants`, {
      channel: 'email', purpose: 'announcement', source: 'operator_recorded', recipientAddress, disclosureVersion,
    }), `Email sent to ${recipientAddress}. The person is on the list after confirming.`);
    if (asked) setAddress('');
  }

  return (
    <section aria-labelledby="audience-title" className="min-w-0 space-y-4 rounded-panel border border-stroke-subtle bg-surface-panel p-6 [overflow-wrap:anywhere]">
      <h2 id="audience-title" className="text-xl font-bold">Who gets them</h2>
      <p>{confirmed.length} confirmed{waiting.length ? `, ${waiting.length} not answered yet` : ''}</p>
      <form className="space-y-3" onSubmit={(event) => void ask(event)}>
        <label className="block text-sm"><span>Email address</span>
          <input type="email" className="field mt-2 py-3" required maxLength={254} autoComplete="off" aria-describedby="audience-hint" value={address} disabled={busy} onChange={(event) => setAddress(event.target.value)} />
        </label>
        <p id="audience-hint" className="text-sm leading-6 text-fg-secondary">Add only people who told you that they want your announcements. Each gets one email that asks them to confirm. Nothing else is sent until they do.</p>
        <Button type="submit" busy={busy}>Ask to confirm</Button>
      </form>
      {active.length ? <details>
        <summary className="cursor-pointer text-sm">Show the list</summary>
        <ul className="mt-2 divide-y divide-stroke-subtle">{[...confirmed, ...waiting].map((grant) => (
          <li key={grant.id} className="space-y-3 py-3">
            <p>{grant.recipientAddress}<span className="block text-sm text-fg-secondary">{grant.verifiedAt ? `Confirmed, ${formatShowTime(grant.verifiedAt, undefined)}` : `Asked, ${formatShowTime(grant.grantedAt, undefined)}`}</span></p>
            <ConfirmAction
              action="Remove"
              question={<p>{grant.recipientAddress} gets no more announcements from this workspace. The person is not told.</p>}
              keep="Keep on the list"
              confirming="danger"
              disabled={busy}
              onConfirm={() => void run(() => postJSON(`${path}/consent-grants/${grant.id}/withdraw`, {}), `${grant.recipientAddress} removed.`)}
            />
          </li>
        ))}</ul>
      </details> : null}
      {stopped.length ? <details>
        <summary className="cursor-pointer text-sm">Removed or unsubscribed ({stopped.length})</summary>
        <ul className="mt-2 space-y-1 text-sm text-fg-secondary">{stopped.map((grant) => <li key={grant.id}>{grant.recipientAddress}, {formatShowTime(grant.withdrawnAt ?? '', undefined)}</li>)}</ul>
      </details> : null}
    </section>
  );
}
