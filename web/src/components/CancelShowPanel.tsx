import type { ReactNode } from 'react';
import { ConfirmAction } from '../ui/ConfirmAction';

interface TakeOffProps {
  title: string;
  paid: boolean;
  disabled: boolean;
}

/** Asks the owner of a show to confirm that it does not go on as planned. */
function TakeOffPanel({ action, effect, question, keep, danger, disabled, onConfirm }: { action: string; effect: string; question: ReactNode; keep: string; danger?: boolean; disabled: boolean; onConfirm: () => void }) {
  return (
    <section className="rounded-panel border border-stroke-subtle bg-surface-panel p-6 text-sm leading-6 text-fg-secondary">
      <h2 className="text-2xl font-bold text-fg-primary">{action}</h2>
      <p className="mt-2 mb-3">{effect}</p>
      <ConfirmAction action={action} question={<p>{question}</p>} keep={keep} confirming={danger ? 'danger' : 'primary'} disabled={disabled} onConfirm={onConfirm} />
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
