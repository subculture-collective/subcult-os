import { useState } from 'react';
import { Button } from '../ui/Button';

/** Cancels a published show once its owner has confirmed it. */
export function CancelShowPanel({ title, paid, disabled, onCancel }: { title: string; paid: boolean; disabled: boolean; onCancel: () => void }) {
  const [confirming, setConfirming] = useState(false);
  return (
    <section className="rounded-panel border border-stroke-subtle bg-surface-panel p-6 text-sm leading-6 text-fg-secondary">
      <h2 className="text-2xl font-bold text-fg-primary">Cancel the show</h2>
      <p className="mt-2">Ticket sales stop, the door admits nobody, and the public page says that the show is cancelled.</p>
      {confirming ? (
        <div role="group" aria-label="Cancel the show" className="mt-3 border-t border-stroke-subtle pt-3">
          <p className="text-fg-primary [overflow-wrap:anywhere]">
            Cancel {title}? You cannot undo this. Guests are not emailed, so tell them yourself.
            {paid ? ' Nobody is refunded until you do that, which is the next step on this page.' : ''}
          </p>
          <div className="mt-3 flex flex-wrap gap-3">
            <Button variant="danger" disabled={disabled} onClick={onCancel}>Cancel the show</Button>
            <Button variant="ghost" autoFocus onClick={() => setConfirming(false)}>Keep the show</Button>
          </div>
        </div>
      ) : (
        <Button variant="secondary" className="mt-3" disabled={disabled} onClick={() => setConfirming(true)}>Cancel the show…</Button>
      )}
    </section>
  );
}
