import { useState, type FormEvent } from 'react';
import { postJSON } from '../api';
import type { CurrentWorkspaceDTO, InvitationCreatedDTO, WorkspaceRole } from '../domain';
import { Button } from '../ui/Button';

type InviteRole = 'participant' | 'crew';

type WorkspaceInviteFormProps = {
  workspaceId: string;
  role: WorkspaceRole;
  onInvited: (invitation: CurrentWorkspaceDTO['invitations'][number]) => void;
  setError: (text: string | null) => void;
};

/** Render it with a key that names the workspace. */
export function WorkspaceInviteForm({ workspaceId, role, onInvited, setError }: WorkspaceInviteFormProps) {
  const [email, setEmail] = useState('');
  const [inviteRole, setInviteRole] = useState<InviteRole>('participant');
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);

  if (role !== 'owner') return null;

  async function invite(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const recipient = email.trim();
    if (!recipient) {
      setError('Enter an email address before creating an invite.');
      return;
    }
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const { id, email: invited, role: invitedRole, token } = await postJSON<InvitationCreatedDTO>(`/api/workspaces/${workspaceId}/invitations`, { email: recipient, role: inviteRole });
      setEmail('');
      onInvited({ id, email: invited, role: invitedRole, token, acceptedAt: null });
      setNotice(`Invite created for ${invited}. Email is queued; delivery has not been confirmed.`);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : 'Unable to create invite');
    } finally {
      setBusy(false);
    }
  }

  return (
    <form id="invite-member" className="rounded-panel border border-stroke-subtle bg-surface-panel p-6" onSubmit={(event) => void invite(event)}>
      <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Invite member</p>
      <p className="mt-2 text-sm leading-6 text-fg-secondary">Create a member invitation and queue its email. The invitation appears below; email delivery is a separate step.</p>
      <fieldset className="mt-4 space-y-2 text-sm" disabled={busy}>
        <legend className="text-fg-secondary">Access</legend>
        <label className="flex items-start gap-3">
          <input type="radio" name="invite-role" value="participant" checked={inviteRole === 'participant'} onChange={() => setInviteRole('participant')} />
          <span><span className="text-fg-primary">Participant</span><span className="block text-fg-muted">Their own shifts and open places only.</span></span>
        </label>
        <label className="flex items-start gap-3">
          <input type="radio" name="invite-role" value="crew" checked={inviteRole === 'crew'} onChange={() => setInviteRole('crew')} />
          <span><span className="text-fg-primary">Crew</span><span className="block text-fg-muted">Events, run of show, roles and their own shifts. No contacts or operator notes.</span></span>
        </label>
      </fieldset>
      <label className="mt-4 block space-y-2 text-sm">
        <span className="text-fg-secondary">Email</span>
        <input
          className="field py-3"
          type="email"
          autoComplete="email"
          required
          disabled={busy}
          value={email}
          onChange={(event) => {
            setEmail(event.target.value);
            setNotice(null);
          }}
        />
      </label>
      <Button className="mt-4 w-full" type="submit" busy={busy}>
        {busy ? 'Creating…' : 'Create invite'}
      </Button>
      <p role="status" aria-atomic="true" className={notice ? 'mt-3 rounded-control border border-status-success/20 bg-status-surface-success px-4 py-3 text-sm text-status-success' : 'sr-only'}>{notice ?? ''}</p>
    </form>
  );
}
