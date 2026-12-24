import { MoneySummary } from '../components/MoneySummary';
import type { PublicClosedShowDTO } from '../domain';
import { publicCardClass, publicEyebrowClass, publicPageInnerClass, publicPageShellClass } from '../modules/publicUi/publicUi';
import { formatShowTime } from '../modules/showTime/showTime';

/** The public page of a show that is over and whose organizers published its money summary. */
export function ClosedShowView({ show }: { show: PublicClosedShowDTO }) {
  return (
    <main className={publicPageShellClass}>
      <section className={`${publicPageInnerClass} min-w-0 [overflow-wrap:anywhere]`}>
        <header className={publicCardClass}>
          <p className={publicEyebrowClass}>This show is over</p>
          <h1 className="mt-3 text-4xl font-bold text-fg-primary">{show.title}</h1>
          <p className="mt-3 text-sm text-fg-secondary">{formatShowTime(show.startsAt, show.timeZone)}</p>
        </header>
        <section className={publicCardClass}>
          <h2 className="mb-4 text-2xl font-bold text-fg-primary">Where the money went</h2>
          <MoneySummary summary={show.moneySummary} />
        </section>
        <a className="text-sm font-bold text-fg-primary underline underline-offset-4" href="/discover">Discover events</a>
      </section>
    </main>
  );
}
