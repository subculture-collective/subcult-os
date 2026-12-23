import type { CurrentWorkspaceDTO } from '../domain';
import { roleLabel } from '../modules/workspace/memberAuthority';

function formatShortDateTime(value: string) {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : new Intl.DateTimeFormat([], { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' }).format(date);
}

export function WorkspaceInvitationsPanel({ invitations }: { invitations: CurrentWorkspaceDTO['invitations'] }) {
  return (
    <section className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
      <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Invitations</p>
      <p className="mt-2 text-sm leading-6 text-fg-secondary">Pending and accepted invites. A link shows while its token is available.</p>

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
                <a className="btn-primary mt-3 inline-flex px-3 text-xs" href={`/invite/${invitation.token}`}>
                  Open invite
                </a>
              ) : null}
            </article>
          );
        })}
      </div>
    </section>
  );
}
