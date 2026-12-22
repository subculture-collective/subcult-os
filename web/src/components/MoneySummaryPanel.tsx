import { useRef, useState } from 'react';
import { api, deleteJSON, postJSON } from '../api';
import type { MoneySummaryDraftDTO, MoneySummaryEntryDTO, PublicMoneySummaryDTO } from '../domain';
import { formatDateTime, formatMoney } from '../modules/eventEditor/eventEditorModel';
import { usePanel, type PageNotices } from '../modules/panels/usePanel';
import { Button } from '../ui/Button';
import { Notice } from '../ui/Notice';
import { MoneySummary, moneyCategories } from './MoneySummary';

type Category = MoneySummaryEntryDTO['category'];
const incomeCategories: Category[] = ['tickets', 'door', 'bar', 'merch', 'donations', 'other_income'];
const expenseCategories: Category[] = ['performers', 'venue', 'crew', 'equipment', 'promotion', 'fees', 'donated', 'other_costs'];

/** Categories for people, where one payment on its own shows what someone was paid. */
function soloPayments(entries: MoneySummaryEntryDTO[]) {
  return (['performers', 'crew'] as const).filter((category) => entries.filter((entry) => entry.category === category).length === 1);
}

/** Lets an owner or finance member publish where a closed show's money went. Off until they publish it. */
export function MoneySummaryPanel({ eventId, notices }: { eventId: string; notices: PageNotices }) {
  const path = `/api/events/${eventId}/money-summary`;
  // Choices not yet published, kept when the figures are loaded again.
  const chosen = useRef<{ categories: Record<string, Category>; remainder?: MoneySummaryDraftDTO['remainder'] }>({ categories: {} });
  const { data: draft, setData, loading, busy, change, reload } = usePanel<MoneySummaryDraftDTO>({
    load: async () => withChoices(await api<MoneySummaryDraftDTO>(path)),
    loadError: 'Unable to load the money summary',
    notices,
  });
  const [editing, setEditing] = useState(false);
  const [preview, setPreview] = useState<PublicMoneySummaryDTO | null>(null);

  function withChoices(loaded: MoneySummaryDraftDTO): MoneySummaryDraftDTO {
    const { categories, remainder } = chosen.current;
    return {
      ...loaded, remainder: remainder ?? loaded.remainder,
      entries: loaded.entries.map((entry) => ({ ...entry, category: categories[entry.key] ?? entry.category })),
    };
  }

  function choose(choice: { categories?: Record<string, Category>; remainder?: MoneySummaryDraftDTO['remainder'] }) {
    chosen.current = { ...chosen.current, ...choice, categories: { ...chosen.current.categories, ...choice.categories } };
    setPreview(null);
    setData((current) => current && withChoices(current));
  }

  function choices({ revision, remainder, entries }: MoneySummaryDraftDTO) {
    return { revision, remainder, categories: Object.fromEntries(entries.map((entry) => [entry.key, entry.category])) };
  }

  function refresh() {
    setPreview(null);
    void reload();
  }

  function publish(current: MoneySummaryDraftDTO) {
    void change('publish', {
      request: () => api<MoneySummaryDraftDTO>(path, { method: 'PUT', body: JSON.stringify(choices(current)) }),
      done: (published) => {
        setData(() => published);
        setPreview(null);
        setEditing(false);
        notices.setMessage('Money summary published');
      },
      error: 'Unable to publish the money summary',
    });
  }

  function withdraw() {
    void change('withdraw', {
      request: () => deleteJSON(path),
      done: () => {
        setData((current) => current && { ...current, published: null });
        notices.setMessage('Money summary withdrawn');
      },
      error: 'Unable to withdraw the money summary',
    });
  }

  const published = draft?.published;
  const solo = draft ? soloPayments(draft.entries) : [];

  return (
    <section className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
      <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Public money summary</p>
      <h2 className="mt-2 text-2xl font-bold text-fg-primary">Show where the money went</h2>
      <p className="mt-2 text-sm leading-6 text-fg-secondary">
        {published
          ? `Public since ${formatDateTime(published.publishedAt)}, at this event's public link.`
          : 'Off. If you publish one, anyone with this event’s public link can see the totals. They never see names or notes.'}
      </p>
      {published?.outOfDate ? <div className="mt-4"><Notice tone="warning">Your records changed after you published this. The public page says it may be out of date until you update or withdraw it.</Notice></div> : null}

      {draft && !draft.entries.length ? <p className="mt-4 text-sm leading-6 text-fg-secondary">There are no ticket sales, adjustments or recorded payments to publish.</p> : null}
      {loading ? <p className="mt-4 text-sm text-fg-secondary">Loading…</p> : null}

      {draft && editing ? (
        <div className="mt-4 space-y-4">
          <p className="text-sm leading-6 text-fg-secondary">Choose a category for each amount. Your labels stay private.</p>
          <ul className="space-y-3">
            {draft.entries.map((entry) => (
              <li key={entry.key} className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4 text-sm">
                <label className="block space-y-2">
                  <span className="flex justify-between gap-4 font-semibold text-fg-primary">
                    <span className="min-w-0 [overflow-wrap:anywhere]">{entry.label}</span>
                    <span className="shrink-0">{entry.direction === 'expense' ? '−' : ''}{formatMoney(entry.amountCents, entry.currency)}</span>
                  </span>
                  <select className="field py-3" value={entry.category} disabled={busy !== null}
                    onChange={(event) => choose({ categories: { [entry.key]: event.target.value as Category } })}>
                    {(entry.direction === 'income' ? incomeCategories : expenseCategories).map((category) => <option key={category} value={category}>{moneyCategories[category]}</option>)}
                  </select>
                </label>
              </li>
            ))}
          </ul>
          <label className="block space-y-2 text-sm">
            <span className="text-fg-secondary">What happened to the money left over?</span>
            <select className="field py-3" value={draft.remainder} disabled={busy !== null}
              onChange={(event) => choose({ remainder: event.target.value as MoneySummaryDraftDTO['remainder'] })}>
              <option value="unspecified">Don’t say</option>
              <option value="next_show">Kept for the next show</option>
              <option value="organizers">Kept by the organizers</option>
            </select>
          </label>
          {draft.unpaid.map((amount) => (
            <Notice key={amount.currency} tone="warning">Bills of {formatMoney(amount.amountCents, amount.currency)} are not recorded as paid, so the summary leaves them out.</Notice>
          ))}
          {solo.map((category) => (
            <Notice key={category} tone="warning">{moneyCategories[category]} holds one payment. People who know who was paid can see how much they got.</Notice>
          ))}
          {preview ? (
            <div className="rounded-2xl border border-stroke-subtle p-4">
              <h3 className="mb-4 text-xs uppercase tracking-[0.2em] text-fg-muted">What the public will see</h3>
              <MoneySummary summary={preview} />
            </div>
          ) : null}
        </div>
      ) : null}

      {draft?.entries.length || published ? (
        <div className="mt-4 flex flex-wrap gap-3">
          {draft && editing ? (
            <>
              {preview ? (
                <Button disabled={busy !== null} onClick={() => publish(draft)}>{published ? 'Update the public summary' : 'Publish'}</Button>
              ) : (
                <Button disabled={busy !== null} onClick={() => void change('preview', {
                  request: () => postJSON<PublicMoneySummaryDTO>(`${path}/preview`, choices(draft)),
                  done: setPreview,
                  error: 'Unable to preview the money summary',
                })}>Preview</Button>
              )}
              <Button variant="secondary" disabled={busy !== null} onClick={refresh}>Reload figures</Button>
              <Button variant="ghost" disabled={busy !== null} onClick={() => { setEditing(false); setPreview(null); }}>Close</Button>
            </>
          ) : (
            <Button variant="secondary" disabled={busy !== null} onClick={() => { setEditing(true); refresh(); }}>{published ? 'Change it' : 'Prepare a summary'}</Button>
          )}
          {published ? <Button variant="danger" disabled={busy !== null} onClick={withdraw}>Withdraw</Button> : null}
        </div>
      ) : null}
    </section>
  );
}
