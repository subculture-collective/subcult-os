import type { PublicMoneyCategoryDTO, PublicMoneySummaryDTO } from '../domain';
import { formatDateTime, formatMoney } from '../modules/eventEditor/eventEditorModel';

export const moneyCategories: Record<PublicMoneyCategoryDTO['category'], string> = {
  tickets: 'Tickets', door: 'Door', bar: 'Bar', merch: 'Merch', donations: 'Donations', other_income: 'Other income',
  performers: 'Performers', venue: 'Venue', crew: 'Crew', equipment: 'Sound and equipment', promotion: 'Promotion',
  fees: 'Payment fees', donated: 'Given to a cause', other_costs: 'Other costs',
};
const leftOver: Record<PublicMoneySummaryDTO['remainder'], string> = {
  next_show: 'Kept for the next show', organizers: 'Kept by the organizers', unspecified: 'Left over',
};

function Totals({ title, total, lines, currency }: { title: string; total: number; lines: PublicMoneyCategoryDTO[]; currency: string }) {
  return (
    <div>
      <h3 className="flex justify-between gap-4 border-b border-stroke-subtle pb-2 font-bold text-fg-primary">
        <span>{title}</span><span>{formatMoney(total, currency)}</span>
      </h3>
      <dl className="mt-2 space-y-2">
        {lines.map((line) => (
          <div key={line.category} className="flex justify-between gap-4">
            <dt>{moneyCategories[line.category]}</dt><dd>{formatMoney(line.amountCents, currency)}</dd>
          </div>
        ))}
      </dl>
    </div>
  );
}

/** A money summary exactly as the public sees it. */
export function MoneySummary({ summary }: { summary: PublicMoneySummaryDTO }) {
  return (
    <div className="space-y-6 text-sm leading-6 text-fg-secondary">
      {summary.currencies.map(({ currency, in: moneyIn, out, inCents, outCents, remainderCents }) => (
        <div key={currency} className="space-y-4">
          <div className="grid gap-6 sm:grid-cols-2">
            <Totals title="Money in" total={inCents} lines={moneyIn} currency={currency} />
            <Totals title="Money out" total={outCents} lines={out} currency={currency} />
          </div>
          <p className="flex justify-between gap-4 rounded-2xl bg-surface-inset p-4 font-bold text-fg-primary">
            <span>{remainderCents < 0 ? 'Short by' : leftOver[summary.remainder]}</span>
            <span>{formatMoney(Math.abs(remainderCents), currency)}</span>
          </p>
        </div>
      ))}
      <p>
        Published by the organizers on {formatDateTime(summary.publishedAt)}, from their own records. It shows totals only.
        {summary.outOfDate ? ' Their records have changed since then, so these totals may be out of date.' : ''}
      </p>
    </div>
  );
}
