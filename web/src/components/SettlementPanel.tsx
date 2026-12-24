import { useEffect, useState, type FormEvent } from 'react';
import { api, postJSON } from '../api';
import type { EventSettlementDTO } from '../domain';
import { loadEventEditorSettlement } from '../modules/eventEditor/eventEditorLoaders';
import {
  adjustmentAmountError,
  emptySettlementAdjustmentForm,
  formatMoney,
  formatSignedMoney,
  settlementAdjustmentPayload,
  settlementAdjustmentsEmptyCopy,
  settlementAdjustmentsLockedCopy,
  formatDateTime,
  settlementLockedCopy,
  settlementStatusLabel,
} from '../modules/eventEditor/eventEditorModel';
import { downloadSettlementExport, downloadSettlementReport } from '../modules/eventEditor/settlementExport';
import { usePanel, type PageNotices } from '../modules/panels/usePanel';
import { ConfirmAction } from '../ui/ConfirmAction';
import { MoneyField } from './MoneyField';
import { MoneySummaryPanel } from './MoneySummaryPanel';

type SettlementPanelProps = {
  eventId: string;
  canManage: boolean;
  /** A cancelled show has no public money summary. */
  cancelled: boolean;
  notices: PageNotices;
  /** The page shows one notice for the report and the settlement together. */
  onDenied: (denied: boolean) => void;
};

/** The settlement of a closed event. Render it with a key that names the event. */
export function SettlementPanel({ eventId, canManage, cancelled, notices, onDenied }: SettlementPanelProps) {
  const { data: settlement, setData, denied, busy, change } = usePanel<EventSettlementDTO>({
    load: () => loadEventEditorSettlement(api, eventId),
    loadError: 'Unable to load settlement',
    notices,
  });
  const [form, setForm] = useState(emptySettlementAdjustmentForm);

  useEffect(() => {
    onDenied(denied);
    return () => onDenied(false);
  }, [denied, onDenied]);

  if (!settlement) return null;
  const open = settlement.status === 'open';

  function addAdjustment(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    void change('adjust', {
      request: () => postJSON<EventSettlementDTO>(`/api/events/${eventId}/settlement/adjustments`, settlementAdjustmentPayload(form)),
      done: (updated) => {
        setData(() => updated);
        setForm(emptySettlementAdjustmentForm());
      },
      success: (updated) => `Added the adjustment. The net total is ${formatMoney(updated.netTotalCents, updated.currency)}.`,
      error: 'Unable to add adjustment',
    });
  }

  function finalize() {
    void change('finalize', {
      request: () => postJSON<EventSettlementDTO>(`/api/events/${eventId}/settlement/finalize`, {}),
      done: (finalized) => {
        setData(() => finalized);
        notices.setMessage('Settlement finalized');
      },
      error: 'Unable to finalize settlement',
    });
  }

  function download(request: () => Promise<void>, error: string) {
    void change('export', { request, error });
  }

  return (
    <>
      <section className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
        <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Settlement closeout</p>
        <h2 className="mt-2 text-2xl font-bold text-fg-primary">Review adjustments</h2>
        <p className="mt-2 text-sm text-fg-secondary">Status: {settlementStatusLabel(settlement.status)}</p>

        {canManage ? (
          <div className="mt-4 flex flex-wrap gap-3">
            <button
              className="btn-primary px-4"
              type="button"
              onClick={() => download(() => downloadSettlementExport(eventId), 'Unable to download settlement CSV')}
              disabled={busy !== null}
            >
              {busy === 'export' ? 'Preparing export…' : 'Download settlement CSV'}
            </button>
            <button
              className="btn-secondary px-4 text-sm"
              type="button"
              disabled={busy !== null}
              onClick={() => download(() => downloadSettlementReport(eventId, 'markdown'), 'Unable to download settlement report')}
            >
              Download Markdown report
            </button>
            <button
              className="btn-secondary px-4 text-sm"
              type="button"
              disabled={busy !== null}
              onClick={() => download(() => downloadSettlementReport(eventId, 'print'), 'Unable to download settlement report')}
            >
              Download printable HTML
            </button>
          </div>
        ) : null}

        {settlement.status === 'finalized' ? (
          <div className="mt-4 rounded-2xl border border-status-success/20 bg-status-surface-success p-4 text-sm text-status-success">
            <p className="font-medium">Settlement locked</p>
            <p className="mt-2 leading-6">{settlementLockedCopy(settlement.finalizedAt, settlement.finalizedByName)}</p>
          </div>
        ) : null}

        <div className="mt-4 grid grid-cols-[repeat(auto-fit,minmax(min(12rem,100%),1fr))] gap-3">
          <div className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
            <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Gross revenue</p>
            <p className="mt-2 text-lg font-bold text-fg-primary">{formatMoney(settlement.grossPaidRevenueCents, settlement.currency)}</p>
          </div>
          <div className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
            <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Adjustment total</p>
            <p className="mt-2 text-lg font-bold text-fg-primary">{formatSignedMoney(settlement.adjustmentTotalCents, settlement.currency)}</p>
          </div>
          <div className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
            <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Net total</p>
            <p className="mt-2 text-lg font-bold text-fg-primary">{formatMoney(settlement.netTotalCents, settlement.currency)}</p>
          </div>
        </div>

        <div className="mt-4 rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
          <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Adjustments</p>
          {settlement.adjustments.length > 0 ? (
            <div className="mt-3 space-y-3">
              {settlement.adjustments.map((adjustment) => (
                <div key={adjustment.id} className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div>
                      <p className="text-sm font-semibold text-fg-primary">{adjustment.label}</p>
                      <p className="mt-1 text-sm leading-6 text-fg-secondary">{adjustment.reason}</p>
                      <p className="mt-1 text-xs text-fg-muted">Added by {adjustment.createdByName ?? 'someone without a name'} on {formatDateTime(adjustment.createdAt)}</p>
                    </div>
                    <p className="text-sm font-semibold text-fg-primary">{formatSignedMoney(adjustment.amountCents, settlement.currency)}</p>
                  </div>
                </div>
              ))}
            </div>
          ) : (
            <p className="mt-3 text-sm leading-6 text-fg-secondary">{settlementAdjustmentsEmptyCopy()}</p>
          )}
        </div>

        {open && canManage ? (
          <div className="mt-4">
            <ConfirmAction
              action="Finalize settlement" keep="Not yet" opening="primary" disabled={busy !== null} onConfirm={finalize}
              question={<p>Finalize the settlement with a net total of {formatMoney(settlement.netTotalCents, settlement.currency)}? Nobody can add an adjustment after that, and you cannot undo this.</p>}
            />
          </div>
        ) : null}

        {open && canManage ? (
          <form className="mt-4 space-y-4 rounded-2xl border border-stroke-subtle bg-surface-inset p-4" onSubmit={addAdjustment}>
            <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Add adjustment</p>
            <MoneyField
              label="Amount in USD"
              value={form.amountDollars}
              onChange={(amountDollars) => setForm((current) => ({ ...current, amountDollars }))}
              error={adjustmentAmountError(form.amountDollars)}
              placeholder="-2.00"
              disabled={busy !== null}
            />
            <label className="block space-y-2 text-sm">
              <span className="text-fg-secondary">Label</span>
              <input
                className="field py-3"
                value={form.label}
                onChange={(event) => setForm((current) => ({ ...current, label: event.target.value }))}
                required
                disabled={busy !== null}
              />
            </label>
            <label className="block space-y-2 text-sm">
              <span className="text-fg-secondary">Reason</span>
              <textarea
                className="field min-h-28 py-3"
                value={form.reason}
                onChange={(event) => setForm((current) => ({ ...current, reason: event.target.value }))}
                required
                disabled={busy !== null}
              />
            </label>
            <button className="btn-primary px-4" type="submit" disabled={busy !== null}>
              {busy === 'adjust' ? 'Saving…' : 'Add adjustment'}
            </button>
          </form>
        ) : !open ? (
          <p className="mt-4 rounded-2xl border border-stroke-subtle bg-surface-inset p-4 text-sm leading-6 text-fg-secondary">{settlementAdjustmentsLockedCopy()}</p>
        ) : null}
      </section>
      {!open && canManage && !cancelled ? <MoneySummaryPanel key={`money-summary:${eventId}`} eventId={eventId} notices={notices} /> : null}
    </>
  );
}
