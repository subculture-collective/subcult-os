import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import type { FormEvent } from 'react';
import { ApiError } from '../api';
import type { CurrentWorkspaceDTO, MemberDTO } from '../domain';
import { MemberAccessControls } from '../components/MemberAccessControls';
import { MembershipAccess } from '../components/MembershipAccess';
import { roleHint, roleLabel } from '../modules/workspace/memberAuthority';
import { assignableMemberRoles, changeWorkspaceMemberEnd, changeWorkspaceMemberRole, editableMemberRole, loadMemberRoleWorkspace, removeWorkspaceMember } from '../modules/workspace/memberRoleWrites';
import type { AssignableMemberRole } from '../modules/workspace/memberRoleWrites';
import { ActionNotice } from '../ui/ActionNotice';
import { Button } from '../ui/Button';
import { Notice } from '../ui/Notice';

export function MemberRolesView({ workspaceId }: { workspaceId: string }) {
  const [workspace, setWorkspace] = useState<CurrentWorkspaceDTO | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [drafts, setDrafts] = useState<Record<string, AssignableMemberRole>>({});
  const [actioning, setActioning] = useState<string | null>(null);
  const [reloadRequired, setReloadRequired] = useState(false);
  const [notice, setNotice] = useState('');
  const active = useRef(true);
  const pending = useRef(false);
  const blocked = useRef(false);
  const readVersion = useRef(0);
  const currentWorkspace = useRef(workspace);

  useLayoutEffect(() => {
    active.current = true;
    return () => { active.current = false; readVersion.current += 1; };
  }, []);

  async function refresh() {
    const version = ++readVersion.current;
    setLoading(true);
    setError(null);
    try {
      const fresh = await loadMemberRoleWorkspace(workspaceId);
      if (!active.current || version !== readVersion.current) return false;
      currentWorkspace.current = fresh;
      blocked.current = false;
      setWorkspace(fresh);
      setDrafts({});
      setReloadRequired(false);
      return true;
    } catch (caught) {
      if (!active.current || version !== readVersion.current) return false;
      currentWorkspace.current = null;
      blocked.current = true;
      setWorkspace(null);
      setDrafts({});
      setNotice('');
      setError(caught instanceof ApiError && (caught.status === 401 || caught.status === 403)
        ? 'Workspace role access is unavailable. Sign in or refresh to check access.'
        : 'Unable to read this workspace. Refresh before changing any roles.');
      setReloadRequired(true);
      return false;
    } finally {
      if (active.current && version === readVersion.current) setLoading(false);
    }
  }

  useEffect(() => { void refresh(); }, [workspaceId]);

  async function change(membership: MemberDTO, write: () => Promise<unknown>, saved: string) {
    if (!active.current || pending.current || blocked.current || currentWorkspace.current?.id !== workspaceId || currentWorkspace.current.role !== 'owner') return;
    pending.current = true;
    setActioning(membership.id);
    setError(null);
    setNotice('');
    try {
      await write();
      if (!active.current) return;
      setNotice(`${saved} Checking current workspace access…`);
      const reloaded = await refresh();
      if (!active.current) return;
      setNotice(reloaded ? `${saved} Current workspace access is shown below.` : `${saved} Current workspace access could not be refreshed. Refresh to inspect it before another change.`);
    } catch (caught) {
      if (!active.current) return;
      if (caught instanceof ApiError && (caught.status === 400 || caught.status === 409)) {
        // A validation/last-owner rejection is known not to have saved anything.
        setError(caught.message);
      } else {
        blocked.current = true;
        setReloadRequired(true);
        if (caught instanceof ApiError && (caught.status === 401 || caught.status === 403)) {
          currentWorkspace.current = null;
          setWorkspace(null);
          setDrafts({});
          setError('Workspace role access is unavailable. Sign in or refresh to check access.');
        } else {
          setError('It is not certain that this change was saved. Refresh and inspect this workspace before another change.');
        }
      }
    } finally {
      if (active.current) { pending.current = false; setActioning(null); }
    }
  }

  function assignRole(event: FormEvent<HTMLFormElement>, member: MemberDTO, role: AssignableMemberRole | null) {
    event.preventDefault();
    if (!role || member.accessState !== 'active' || role === editableMemberRole(member.role)) return;
    void change(member, () => changeWorkspaceMemberRole(workspaceId, member.id, role), 'Role saved.');
  }

  const canManage = workspace?.role === 'owner';
  return <main className="min-h-screen bg-surface-canvas px-4 py-10 text-fg-primary">
    <section className="mx-auto min-w-0 max-w-4xl space-y-6 [overflow-wrap:anywhere]">
      <header className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
        <h1 className="text-3xl font-bold">Members</h1>
        {workspace ? <p className="mt-2 text-fg-secondary">{workspace.name}</p> : null}
        <p className="mt-2 text-sm text-fg-secondary">Owners decide what each person can do here, how long their access lasts and who leaves. A new role does not bring back access that has ended.</p>
        <div className="mt-4 flex flex-wrap gap-3">
          <a className="btn-secondary inline-flex px-4 py-3 text-sm" href={`/workspace?workspaceId=${encodeURIComponent(workspaceId)}`}>Workspace</a>
          <Button variant="secondary" disabled={loading || Boolean(actioning)} onClick={() => { if (!pending.current) { setNotice(''); void refresh(); } }}>Refresh workspace</Button>
          <a className="inline-flex px-4 py-3 text-sm underline" href="/login">Sign in</a>
        </div>
      </header>
      <ActionNotice error={error} message={notice} onDismiss={() => { setError(null); setNotice(''); }} />
      {loading ? <p>Loading current membership access…</p> : workspace ? <>
        {!canManage ? <Notice>This page is read-only for your current workspace access.</Notice> : null}
        <p className="text-sm text-fg-muted">Access status reflects the last workspace refresh. Keep at least one active owner.</p>
        {workspace.members.map(member => {
          const configuredRole = editableMemberRole(member.role);
          const selected = drafts[member.id] ?? configuredRole;
          const editable = canManage && member.accessState === 'active' && configuredRole !== null;
          return <article key={member.id} className="min-w-0 rounded-panel border border-stroke-subtle bg-surface-panel p-6">
            <h2 className="text-lg font-semibold">{member.displayName ?? member.email}</h2>
            <p className="text-sm text-fg-secondary">{member.email}</p>
            <p className="mt-2 text-sm">Configured role: {roleLabel(member.role)}</p>
            <MembershipAccess member={member} />
            {editable ? <form className="mt-4" onSubmit={event => assignRole(event, member, selected)}>
              <fieldset className="space-y-3" disabled={Boolean(actioning) || reloadRequired}>
                <label className="block text-sm">
                  <span>Role to assign</span>
                  <select className="field mt-2 block py-3" value={selected ?? ''} onChange={event => setDrafts(current => ({ ...current, [member.id]: event.target.value as AssignableMemberRole }))}>
                    {assignableMemberRoles.map(role => <option key={role} value={role}>{roleLabel(role)}</option>)}
                  </select>
                </label>
                <p className="text-sm text-fg-secondary">{selected ? roleHint(selected) : 'Choose a role.'}</p>
                <Button type="submit" busy={actioning === member.id} disabled={selected === configuredRole}>Assign {selected ? roleLabel(selected) : ''} role</Button>
              </fieldset>
            </form> : null}
            {canManage ? <MemberAccessControls key={member.expiresAt} member={member} disabled={Boolean(actioning) || reloadRequired}
              onEnd={expiresAt => { void change(member, () => changeWorkspaceMemberEnd(workspaceId, member.id, expiresAt), expiresAt ? 'Last day saved.' : 'End date removed.'); }}
              onRemove={() => { void change(member, () => removeWorkspaceMember(workspaceId, member.id), `${member.displayName ?? member.email} removed.`); }}
            /> : null}
          </article>;
        })}
      </> : null}
    </section>
  </main>;
}
