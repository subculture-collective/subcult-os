import { useEffect } from 'react';
import { api } from '../api';
import type { EventReportDTO } from '../domain';
import { loadEventEditorReport } from '../modules/eventEditor/eventEditorLoaders';
import { formatDateTime, formatMoney, reportEndOfNightCopy } from '../modules/eventEditor/eventEditorModel';
import { usePanel, type PageNotices } from '../modules/panels/usePanel';

type EventReportPanelProps = {
  eventId: string;
  notices: PageNotices;
  /** The page shows one notice for the report and the settlement together. */
  onDenied: (denied: boolean) => void;
};

/** The end of night report. Render it with a key that names the event. */
export function EventReportPanel({ eventId, notices, onDenied }: EventReportPanelProps) {
  const { data: report, denied } = usePanel<EventReportDTO>({
    load: () => loadEventEditorReport(api, eventId),
    loadError: 'Unable to load report',
    notices,
  });

  useEffect(() => {
    onDenied(denied);
    return () => onDenied(false);
  }, [denied, onDenied]);

  if (!report) return null;

  return (
    <section className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
      <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Report summary</p>
      <h2 className="mt-2 text-2xl font-bold text-fg-primary">{report.title}</h2>
      <p className="mt-2 text-sm text-fg-secondary">Generated {formatDateTime(report.generatedAt)} by {report.generatedByMemberEmail}</p>
      <p className="mt-3 text-sm leading-6 text-fg-secondary">{reportEndOfNightCopy()}</p>
      <div className="mt-4 grid gap-3 sm:grid-cols-2">
        <div className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
          <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Reserved</p>
          <p className="mt-2 text-lg font-bold text-fg-primary">{report.ticketsReserved}</p>
        </div>
        <div className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
          <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Checked in</p>
          <p className="mt-2 text-lg font-bold text-fg-primary">{report.ticketsCheckedIn}</p>
        </div>
        <div className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
          <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">No-shows</p>
          <p className="mt-2 text-lg font-bold text-fg-primary">{report.noShows}</p>
        </div>
        <div className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
          <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Allocation</p>
          <p className="mt-2 text-lg font-bold text-fg-primary">{report.ticketAllocation}</p>
        </div>
      </div>
      {report.doorLinks?.length ? <div className="mt-4"><h3 className="font-bold">Check-ins by door link</h3><ul>{report.doorLinks.map((link, index) => <li key={index}>{link.label}: {link.count}</li>)}</ul></div> : null}
      {report.settlementSummary?.currency ? (
        <div className="mt-4 rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
          <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Settlement summary</p>
          <div className="mt-3 grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
            <div>
              <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Gross paid revenue</p>
              <p className="mt-2 text-lg font-bold text-fg-primary">
                {formatMoney(report.settlementSummary.grossPaidRevenueCents, report.settlementSummary.currency)}
              </p>
            </div>
            <div>
              <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Paid tickets</p>
              <p className="mt-2 text-lg font-bold text-fg-primary">{report.settlementSummary.paidTicketCount}</p>
            </div>
            <div>
              <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Pending tickets</p>
              <p className="mt-2 text-lg font-bold text-fg-primary">{report.settlementSummary.pendingTicketCount}</p>
            </div>
            <div>
              <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Cancelled tickets</p>
              <p className="mt-2 text-lg font-bold text-fg-primary">{report.settlementSummary.cancelledTicketCount}</p>
            </div>
            <div>
              <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Free tickets</p>
              <p className="mt-2 text-lg font-bold text-fg-primary">{report.settlementSummary.freeTicketCount}</p>
            </div>
            <div>
              <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Reserved total</p>
              <p className="mt-2 text-lg font-bold text-fg-primary">{report.settlementSummary.reservedCount}</p>
            </div>
          </div>
        </div>
      ) : null}
      <div className="mt-4 flex flex-wrap gap-3 text-sm">
        <a className="btn-primary px-4" href={report.publicUrl}>
          Public page
        </a>
        <a className="btn-secondary px-4" href="/workspace">
          Workspace
        </a>
      </div>
    </section>
  );
}
