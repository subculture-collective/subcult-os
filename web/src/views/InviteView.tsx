import { useEffect, useState } from 'react';
import { ApiError, postJSON } from '../api';
import type { WorkspaceDTO } from '../domain';
import { invitedAccess, roleLabel } from '../modules/workspace/memberAuthority';
import { Brand } from '../ui/Brand';
import { Notice } from '../ui/Notice';

type InviteState =
  | { phase: 'loading' }
  | { phase: 'joined'; workspace: WorkspaceDTO }
  | { phase: 'signed-out' }
  | { phase: 'refused'; message: string };

const headings: Record<InviteState['phase'], string> = {
  loading: 'Accept your invitation',
  joined: 'You are in',
  'signed-out': 'Accept your invitation',
  refused: 'This link did not work',
};

/** Joins the workspace as soon as the page opens. Opening it again does no harm. */
export function InviteView({ token }: { token: string }) {
  const [state, setState] = useState<InviteState>({ phase: 'loading' });
  const next = encodeURIComponent(`/invite/${token}`);

  useEffect(() => {
    let cancelled = false;
    const show = (shown: InviteState) => { if (!cancelled) setState(shown); };
    show({ phase: 'loading' });
    postJSON<WorkspaceDTO>(`/api/invitations/${encodeURIComponent(token)}/accept`, {}).then(
      (workspace) => show({ phase: 'joined', workspace }),
      (caught) => show(caught instanceof ApiError && caught.status === 401
        ? { phase: 'signed-out' }
        : { phase: 'refused', message: caught instanceof Error ? caught.message : 'Unable to accept the invitation' }),
    );
    return () => { cancelled = true; };
  }, [token]);

  return (
    <main className="min-h-screen px-4 py-6 text-fg-primary sm:px-6 lg:px-8">
      <section className="mx-auto flex min-h-[calc(100vh-3rem)] w-full max-w-2xl flex-col justify-center">
        <Brand className="mb-4" />
        <div className="rounded-panel border border-stroke-subtle bg-surface-panel p-6 sm:p-8">
          <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Invitation</p>
          <h1 className="mt-3 text-3xl font-bold text-fg-primary">{headings[state.phase]}</h1>

          <div className="mt-6 space-y-6 text-sm leading-6 text-fg-secondary">
            {state.phase === 'loading' ? <p role="status">Checking the invitation…</p> : null}

            {state.phase === 'joined' ? (
              <>
                <Notice tone="success">You joined {state.workspace.name}. Your role is {roleLabel(state.workspace.role).toLowerCase()}.</Notice>
                <p>{invitedAccess(state.workspace.role)}</p>
                <a className="btn-primary inline-flex px-4" href={`/workspace?workspaceId=${state.workspace.id}`}>Open the workspace</a>
              </>
            ) : null}

            {state.phase === 'signed-out' ? (
              <>
                <p>Sign in with the email address the invitation was sent to. If you have no account yet, create one with that address.</p>
                <div className="flex flex-wrap gap-3">
                  <a className="btn-primary px-4" href={`/signup?next=${next}`}>Create account</a>
                  <a className="btn-secondary px-4" href={`/login?next=${next}`}>Sign in</a>
                </div>
              </>
            ) : null}

            {state.phase === 'refused' ? (
              <>
                <Notice tone="danger">{state.message}</Notice>
                <p>Open invitations for the account you are signed in with are on your workspace page.</p>
                <div className="flex flex-wrap gap-3">
                  <a className="btn-primary px-4" href="/workspace">Go to your workspace page</a>
                  <a className="btn-secondary px-4" href={`/login?next=${next}`}>Use another account</a>
                </div>
              </>
            ) : null}
          </div>
        </div>
      </section>
    </main>
  );
}
