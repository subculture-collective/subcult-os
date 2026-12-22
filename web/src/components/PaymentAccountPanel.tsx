import { useRef, useState } from 'react';
import { ApiError, api, postJSON } from '../api';
import type { PaymentAccountDTO, PaymentAccountSetupDTO } from '../domain';
import { usePanel, type PageNotices } from '../modules/panels/usePanel';
import { Button } from '../ui/Button';

// Where Stripe opens accounts. Stripe has the last word: the server says so when it refuses one.
const countries = ['AT', 'AU', 'BE', 'BG', 'BR', 'CA', 'CH', 'CY', 'CZ', 'DE', 'DK', 'EE', 'ES', 'FI', 'FR', 'GB', 'GI', 'GR', 'HK', 'HR', 'HU', 'IE', 'IT', 'JP', 'LI', 'LT', 'LU', 'LV', 'MT', 'MX', 'MY', 'NL', 'NO', 'NZ', 'PL', 'PT', 'RO', 'SE', 'SG', 'SI', 'SK', 'TH', 'US'];
const countryNames = new Intl.DisplayNames(['en'], { type: 'region' });
const countryOptions = countries.map((code) => ({ code, name: countryNames.of(code) ?? code })).sort((left, right) => left.name.localeCompare(right.name));

const statusText: Record<PaymentAccountDTO['status'], string> = {
  none: 'No Stripe account is connected.',
  needs_details: 'Stripe needs more details before this account can take card payments.',
  checking: 'Stripe is checking the details. There is nothing to do until it answers.',
  ready: 'This Stripe account can take card payments.',
  blocked: 'Stripe has not turned on card payments for this account. Sign in to Stripe to see why.',
  disconnected: 'This Stripe account was closed or disconnected. If you refund a guest there now, their ticket here stays valid.',
};

/** The workspace's own Stripe account. Shows nothing where accounts cannot be connected. */
export function PaymentAccountPanel({ workspaceId, canConnect, notices }: { workspaceId: string; canConnect: boolean; notices: PageNotices }) {
  const path = `/api/workspaces/${workspaceId}/payment-account`;
  // Stripe sends people back here with ?stripe=back, or ?stripe=expired when its page was too old.
  const outcome = useRef(new URLSearchParams(window.location.search).get('stripe'));
  const [country, setCountry] = useState('');

  async function load() {
    const url = new URL(window.location.href);
    url.searchParams.delete('stripe');
    window.history.replaceState(null, '', url);
    if (outcome.current === 'expired') notices.setMessage('That Stripe page had expired. Open a new one under Payments.');
    if (outcome.current !== 'back') return api<PaymentAccountDTO>(path);
    try {
      // Coming back does not mean the details were complete, so ask Stripe.
      const checked = await postJSON<PaymentAccountDTO>(`${path}/check`, {});
      notices.setMessage(statusText[checked.status]);
      return checked;
    } catch (caught) {
      const stored = await api<PaymentAccountDTO>(path);
      notices.setError(caught instanceof Error ? caught.message : 'Unable to check the Stripe account');
      return stored;
    } finally {
      outcome.current = null;
    }
  }
  const { data: account, setData, busy, change, reload } = usePanel<PaymentAccountDTO>({ load, loadError: 'Unable to load the Stripe account', notices });
  if (!account?.available) return null;

  const starting = account.status === 'none' || account.status === 'disconnected';
  const chosen = country || account.country || '';

  async function setUp() {
    await change('setup', {
      request: () => postJSON<PaymentAccountSetupDTO>(`${path}/setup`, { country: chosen }).catch((caught: unknown) => {
        // The account was closed, or its country refused: show what is left.
        if (caught instanceof ApiError && caught.status === 409) void reload();
        throw caught;
      }),
      done: ({ url }) => { window.location.href = url; },
      error: 'Unable to open Stripe',
    });
  }

  return (
    <section className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
      <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Payments</p>
      <h2 className="mt-2 text-2xl font-bold text-fg-primary">Your Stripe account</h2>
      <p className="mt-2 text-sm leading-6 text-fg-secondary">{statusText[account.status]}</p>
      {account.accountId ? (
        <p className="mt-2 break-all text-sm leading-6 text-fg-muted">
          {account.accountId}{account.checkedAt ? `, checked ${new Date(account.checkedAt).toLocaleString()}` : ''}
        </p>
      ) : null}

      {account.salesStopped ? (
        <p className="mt-2 text-sm leading-6 text-status-warning">Paid tickets are not on sale until this workspace has a Stripe account that can take payments again. Tickets already sold stay valid.</p>
      ) : (
        <p className="mt-2 text-sm leading-6 text-fg-secondary">
          {account.status === 'ready'
            ? 'New paid tickets are charged on it. The money goes to this account, less Stripe’s fees. To refund a guest, refund the payment in Stripe: a full refund also cancels the ticket.'
            : 'Once an account here can take card payments, paid tickets are charged on it and the money goes to that account, less Stripe’s fees.'}
        </p>
      )}

      {!canConnect && account.status !== 'ready' ? <p className="mt-2 text-sm leading-6 text-fg-secondary">A workspace owner can set it up.</p> : null}
      {canConnect && (starting || account.status === 'needs_details') ? (
        <>
          {!account.countryFixed ? (
            <label className="mt-4 block space-y-2 text-sm">
              <span className="text-fg-secondary">Country of the business or person who gets paid</span>
              <select className="field py-3" value={chosen} onChange={(event) => setCountry(event.target.value)} disabled={busy !== null}>
                <option value="" disabled>Choose a country</option>
                {countryOptions.map(({ code, name }) => <option key={code} value={code}>{name}</option>)}
              </select>
            </label>
          ) : null}
          {!starting && account.country && chosen !== account.country ? (
            <p className="mt-2 text-sm leading-6 text-status-warning">Stripe cannot change an account’s country, so this starts again with a new account.</p>
          ) : null}
          <p className="mt-3 text-sm leading-6 text-fg-secondary">
            Stripe asks for identity and bank details on its own pages. Subcult OS does not see them.
          </p>
          <Button className="mt-4 w-full" busy={busy === 'setup'} disabled={busy !== null || !chosen} onClick={() => void setUp()}>
            {busy === 'setup' ? 'Opening Stripe…' : starting ? 'Connect Stripe' : 'Continue on Stripe'}
          </Button>
        </>
      ) : null}
      {account.status === 'blocked' || account.status === 'ready' ? (
        <a className="btn-secondary mt-4 inline-flex w-full items-center justify-center px-5 py-3 text-sm" href="https://dashboard.stripe.com/" target="_blank" rel="noreferrer">Open Stripe</a>
      ) : null}
      {!starting ? (
        <Button variant="ghost" className="mt-2 w-full" busy={busy === 'check'} disabled={busy !== null}
          onClick={() => void change('check', { request: () => postJSON<PaymentAccountDTO>(`${path}/check`, {}), done: (checked) => setData(() => checked), error: 'Unable to check the Stripe account' })}>
          {busy === 'check' ? 'Checking…' : 'Check with Stripe'}
        </Button>
      ) : null}
    </section>
  );
}
