import { useEffect, useRef, useState } from 'react';
import { postJSON } from '../api';
import type { TicketDTO } from '../domain';
import { publicCardClass } from '../modules/publicUi/publicUi';
import { Button } from '../ui/Button';

/** Lets the guest of a free ticket free the place. */
export function GiveBackTicket({ ticket, onChange }: { ticket: TicketDTO; onChange: (ticket: TicketDTO) => void }) {
  const [step, setStep] = useState<'offer' | 'confirm' | 'sending' | 'done'>('offer');
  const [error, setError] = useState<string | null>(null);
  const done = useRef<HTMLParagraphElement>(null);

  // The button that had the focus is gone.
  useEffect(() => { if (step === 'done') done.current?.focus(); }, [step]);

  if (step === 'done') {
    return (
      <p ref={done} role="status" tabIndex={-1} className="border border-status-success/20 bg-status-surface-success px-4 py-3 text-sm font-bold leading-6 text-status-success">
        You gave your ticket back, and somebody else can have the place. We sent you an email about it.
      </p>
    );
  }
  const started = ticket.show ? new Date(ticket.show.startsAt).getTime() <= Date.now() : true;
  if (ticket.paymentStatus !== 'free' || ticket.status === 'checked_in' || ticket.eventCancelled || (started && !ticket.eventPostponed)) return null;

  async function giveBack() {
    setStep('sending');
    setError(null);
    try {
      onChange(await postJSON<TicketDTO>(`/api/tickets/${encodeURIComponent(ticket.code)}/give-back`, {}));
      setStep('done');
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : 'Unable to give this ticket back');
      setStep('confirm');
    }
  }

  return (
    <section aria-labelledby="give-back" className={publicCardClass}>
      <h2 id="give-back" className="text-xl font-bold tracking-[-0.03em] text-fg-primary">Can’t come?</h2>
      <p className="mt-2 text-sm leading-6 text-fg-secondary">
        {step === 'offer' ? 'Give your ticket back, so somebody else can have the place.' : 'Give this ticket back? It will no longer get you in, and you cannot undo this. You can get a new ticket while there are places.'}
      </p>
      {error ? <p role="alert" className="mt-3 text-sm font-bold text-status-danger">{error}</p> : null}
      <div className="mt-4 flex flex-wrap gap-3">
        {step === 'offer' ? <Button variant="secondary" onClick={() => setStep('confirm')}>Give my ticket back…</Button> : (
          <>
            <Button variant="danger" busy={step === 'sending'} onClick={() => void giveBack()}>{step === 'sending' ? 'Giving it back…' : 'Give it back'}</Button>
            <Button variant="ghost" autoFocus disabled={step === 'sending'} onClick={() => { setStep('offer'); setError(null); }}>Keep my ticket</Button>
          </>
        )}
      </div>
    </section>
  );
}
