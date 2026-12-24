import { useState } from 'react';
import { deleteJSON } from '../api';
import type { CurrentWorkspaceDTO } from '../domain';
import { roleLabel } from '../modules/workspace/memberAuthority';
import { Button } from '../ui/Button';

type Invitation = CurrentWorkspaceDTO['invitations'][number];

type WorkspaceInvitationsPanelProps = {
  workspaceId: string;
  invitations: Invitation[];
  canCancel: boolean;
  onCancelled: (invitation: Invitation) => void;
  setError: (text: string | null) => void;
};

function formatShortDateTime(value: string) {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : new Intl.DateTimeFormat([], { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' }).format(date);
}

export function WorkspaceInvitationsPanel({ workspaceId, invitations, canCancel, onCancelled, setError }: WorkspaceInvitationsPanelProps) {
  const [busy, setBusy] = useState(false);

  async function cancel(invitation: Invitation) {
    setBusy(true);
    setError(null);
    try {
      await deleteJSON(`/api/workspaces/${workspaceId}/invitations/${invitation.id}`);
      onCancelled(invitation);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : 'Unable to cancel the invitation');
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
      <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Invitations</p>
      <p className="mt-2 text-sm leading-6 text-fg-secondary">Who was invited and who joined. Cancelling an invitation ends its link.</p>

      <div className="mt-4 space-y-3 text-sm">
        {invitations.length === 0 ? (
          <div className="rounded-2xl border border-dashed border-stroke-subtle bg-surface-inset p-4 text-fg-secondary">
            No invitations yet. Create one above.
          </div>
        ) : null}

        {invitations.map((invitation) => {
          const accepted = invitation.acceptedAt !== null;

          return (
            <article key={invitation.id} className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <p className="font-medium text-fg-primary [overflow-wrap:anywhere]">{invitation.email}</p>
                  <p className="mt-1 text-fg-secondary">{roleLabel(invitation.role)}</p>
                </div>
                <span className={`border px-3 py-1 text-[11px] uppercase tracking-[0.2em] ${accepted ? 'border-status-success/20 bg-status-surface-success text-status-success' : 'border-status-warning/20 bg-status-surface-warning text-status-warning'}`}>
                  {accepted ? 'Accepted' : 'Pending'}
                </span>
              </div>

              {invitation.acceptedAt ? <p className="mt-3 text-fg-secondary">Accepted {formatShortDateTime(invitation.acceptedAt)}</p> : <p className="mt-3 text-fg-muted">Not accepted yet.</p>}

              {invitation.token ? (
                <p className="mt-3 leading-6 text-fg-secondary">
                  If the email does not arrive, send them this link yourself:{' '}
                  <span className="select-all font-mono text-xs text-fg-primary [overflow-wrap:anywhere]">{`${window.location.origin}/invite/${invitation.token}`}</span>
                </p>
              ) : null}

              {canCancel && !accepted ? (
                <Button className="mt-3" variant="ghost" busy={busy} aria-label={`Cancel the invitation for ${invitation.email}`} onClick={() => void cancel(invitation)}>Cancel invitation</Button>
              ) : null}
            </article>
          );
        })}
      </div>
    </section>
  );
}
