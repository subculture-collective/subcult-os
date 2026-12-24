import { useState } from 'react';
import type { ReactNode } from 'react';
import { Button } from './Button';

interface ConfirmActionProps {
  action: string;
  question: ReactNode;
  /** The button that leaves things as they are. */
  keep: string;
  /** How the button looks before it is pressed, and the one that confirms. */
  opening?: 'primary' | 'secondary' | 'danger';
  confirming?: 'primary' | 'danger';
  className?: string;
  disabled: boolean;
  onConfirm: () => void;
}

/** A button that asks before it does something nobody can undo. */
export function ConfirmAction({ action, question, keep, opening = 'secondary', confirming = 'primary', className, disabled, onConfirm }: ConfirmActionProps) {
  const [asking, setAsking] = useState<boolean | null>(null);
  if (!asking) {
    // After "keep", the focus goes back to where it was.
    return <Button variant={opening} className={className} autoFocus={asking === false} disabled={disabled} onClick={() => setAsking(true)}>{action}…</Button>;
  }
  return (
    <div role="group" aria-label={action} className="border-t border-stroke-subtle pt-3 text-sm leading-6">
      <div className="space-y-2 text-fg-primary [overflow-wrap:anywhere]">{question}</div>
      <div className="mt-3 flex flex-wrap gap-3">
        <Button variant={confirming} disabled={disabled} onClick={onConfirm}>{action}</Button>
        <Button variant="ghost" autoFocus onClick={() => setAsking(false)}>{keep}</Button>
      </div>
    </div>
  );
}
