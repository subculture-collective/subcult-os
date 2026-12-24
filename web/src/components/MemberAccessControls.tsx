import { useState } from 'react';
import type { FormEvent } from 'react';
import type { MemberDTO } from '../domain';
import { endOfDay, localDay } from '../modules/workspace/memberRoleWrites';
import { Button } from '../ui/Button';
import { ConfirmAction } from '../ui/ConfirmAction';

interface MemberAccessControlsProps {
  member: MemberDTO;
  disabled: boolean;
  /** Null takes the end date away. */
  onEnd: (expiresAt: string | null) => void;
  onRemove: () => void;
}

/** When a member's access ends, and taking them out of the workspace. */
export function MemberAccessControls({ member, disabled, onEnd, onRemove }: MemberAccessControlsProps) {
  const [day, setDay] = useState(member.expiresAt ? localDay(new Date(member.expiresAt)) : '');
  const name = member.displayName ?? member.email;

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    onEnd(endOfDay(day));
  }

  return (
    <div className="mt-6 space-y-4 border-t border-stroke-subtle pt-4">
      {member.accessState === 'revoked' ? (
        <p className="text-sm text-fg-secondary">To let this person back in, remove them and invite them again.</p>
      ) : member.role === 'owner' ? (
        <p className="text-sm text-fg-secondary">An owner’s access has no end date.</p>
      ) : (
        <form onSubmit={submit}>
          <label className="block text-sm">
            <span>Last day of access (optional)</span>
            <input className="field mt-2 block py-3" type="date" min={localDay(new Date())} disabled={disabled} value={day} onChange={(event) => setDay(event.target.value)} />
          </label>
          <div className="mt-3 flex flex-wrap gap-3">
            <Button type="submit" variant="secondary" disabled={disabled || !day}>Save last day</Button>
            {member.expiresAt ? <Button variant="ghost" disabled={disabled} onClick={() => onEnd(null)}>Remove the end date</Button> : null}
          </div>
        </form>
      )}
      <ConfirmAction
        action="Remove from the workspace" keep="Keep this person" confirming="danger" disabled={disabled} onConfirm={onRemove}
        question={<p>Remove {name}? Their access ends now. What they recorded stays, and so do their shifts and commitments, so give those to someone else. To let them back in, invite them again.</p>}
      />
    </div>
  );
}
