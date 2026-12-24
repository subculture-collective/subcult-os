import { useState } from 'react';
import { deleteJSON, postJSON } from '../api';
import type { PendingInvitationDTO, WorkspaceDTO } from '../domain';
import { invitedAccess, roleLabel } from '../modules/workspace/memberAuthority';
import { Button } from '../ui/Button';

type PendingInvitationsProps = {
  invitations: PendingInvitationDTO[];
  onJoined: (workspace: WorkspaceDTO) => void;
  onDeclined: (invitation: PendingInvitationDTO) => void;
  setError: (text: string | null) => void;
};

/** The workspaces the viewer is invited to. It needs no link from an email. */
export function PendingInvitations({ invitations, onJoined, onDeclined, setError }: PendingInvitationsProps) {
  const [busy, setBusy] = useState(false);

  if (invitations.length === 0) return null;

  async function answer(send: () => Promise<void>) {
    setBusy(true);
    setError(null);
    try {
      await send();
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : 'Unable to answer the invitation');
    } finally {
      setBusy(false);
    }
  }

  return (
    <section aria-label="Your invitations" className="space-y-3">
      {invitations.map((invitation) => (
        <article key={invitation.id} className="rounded-panel border border-status-info/20 bg-status-surface-info p-6">
          <p className="text-xs uppercase tracking-[0.2em] text-status-info">Invitation</p>
          <h2 className="mt-2 text-2xl font-bold text-fg-primary [overflow-wrap:anywhere]">Join {invitation.workspaceName}</h2>
          <p className="mt-2 text-sm leading-6 text-fg-secondary [overflow-wrap:anywhere]">
            {invitation.invitedBy ? `${invitation.invitedBy} invited you. ` : ''}You would join as {roleLabel(invitation.role).toLowerCase()}. {invitedAccess(invitation.role)}
          </p>
          <div className="mt-4 flex flex-wrap gap-3">
            <Button busy={busy} onClick={() => void answer(async () => onJoined(await postJSON<WorkspaceDTO>(`/api/me/invitations/${invitation.id}/accept`, {})))}>Join</Button>
            <Button variant="secondary" busy={busy} onClick={() => void answer(async () => {
              await deleteJSON(`/api/me/invitations/${invitation.id}`);
              onDeclined(invitation);
            })}>No thanks</Button>
          </div>
        </article>
      ))}
    </section>
  );
}
