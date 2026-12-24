import { useState } from 'react';
import type { ReactNode } from 'react';
import { Button } from '../ui/Button';

interface TakeOffProps {
  title: string;
  paid: boolean;
  disabled: boolean;
}

/** Asks the owner of a show to confirm that it does not go on as planned. */
function TakeOffPanel({ action, effect, question, keep, danger, disabled, onConfirm }: { action: string; effect: string; question: ReactNode; keep: string; danger?: boolean; disabled: boolean; onConfirm: () => void }) {
  const [confirming, setConfirming] = useState(false);
  return (
    <section className="rounded-panel border border-stroke-subtle bg-surface-panel p-6 text-sm leading-6 text-fg-secondary">
      <h2 className="text-2xl font-bold text-fg-primary">{action}</h2>
      <p className="mt-2">{effect}</p>
      {confirming ? (
        <div role="group" aria-label={action} className="mt-3 border-t border-stroke-subtle pt-3">
          <p className="text-fg-primary [overflow-wrap:anywhere]">{question}</p>
          <div className="mt-3 flex flex-wrap gap-3">
            <Button variant={danger ? 'danger' : 'primary'} disabled={disabled} onClick={onConfirm}>{action}</Button>
            <Button variant="ghost" autoFocus onClick={() => setConfirming(false)}>{keep}</Button>
          </div>
        </div>
      ) : (
        <Button variant="secondary" className="mt-3" disabled={disabled} onClick={() => setConfirming(true)}>{action}…</Button>
      )}
    </section>
  );
}

/** Cancels a published or postponed show once its owner has confirmed it. */
export function CancelShowPanel({ title, paid, disabled, onCancel }: TakeOffProps & { onCancel: () => void }) {
  return (
    <TakeOffPanel
      action="Cancel the show" keep="Keep the show" danger disabled={disabled} onConfirm={onCancel}
      effect="Ticket sales stop, the door admits nobody, and the public page says that the show is cancelled."
      question={<>Cancel {title}? You cannot undo this. Nobody is emailed{paid ? ' or refunded' : ''} until you ask for it, which is the next step on this page.</>}
    />
  );
}

/** Takes a published show off its date once its owner has confirmed it. */
export function PostponeShowPanel({ title, paid, disabled, onPostpone }: TakeOffProps & { onPostpone: () => void }) {
  return (
    <TakeOffPanel
      action="Postpone the show" keep="Keep the date" disabled={disabled} onConfirm={onPostpone}
      effect="For when there is no new date yet. Ticket sales stop, and tickets stay valid for the date you choose later."
      question={<>Postpone {title}? The public page and each ticket say so, and the door admits nobody until you set a date. Nobody is emailed{paid ? ' or refunded' : ''} until you ask for it, which is the next step on this page.</>}
    />
  );
}
