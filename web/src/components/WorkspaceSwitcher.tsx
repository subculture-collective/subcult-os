import type { ReactNode } from 'react';
import type { WorkspaceDTO } from '../domain';
import { roleLabel } from '../modules/workspace/memberAuthority';

/** Links to every workspace the viewer belongs to. */
export function WorkspaceSwitcher({ workspaces, currentId, children }: { workspaces: WorkspaceDTO[]; currentId: string; children: ReactNode }) {
  return (
    <section className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
      <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Workspace access</p>
      <p className="mt-2 text-sm leading-6 text-fg-secondary">You can work in more than one workspace. Switch here.</p>
      <div className="mt-4 space-y-2 text-sm text-fg-secondary">
        {workspaces.map((summary) => (
          <a
            key={summary.id}
            className={`flex items-center justify-between gap-3 rounded-2xl border px-4 py-3 transition ${
              summary.id === currentId
                ? 'border-action-primary bg-surface-panel ring-1 ring-action-primary'
                : 'border-stroke-subtle bg-surface-inset hover:bg-surface-panel'
            }`}
            href={`/workspace?workspaceId=${summary.id}`}
            aria-current={summary.id === currentId ? 'page' : undefined}
          >
            <span className="min-w-0">
              <span className="block truncate text-fg-primary">{summary.name}</span>
              <span className="mt-1 block text-xs uppercase tracking-[0.2em] text-fg-muted">{roleLabel(summary.role)}</span>
            </span>
            <span
              className={`shrink-0 border px-3 py-1 text-[11px] uppercase tracking-[0.2em] ${
                summary.id === currentId
                  ? 'border-status-success bg-status-surface-success text-status-success'
                  : 'border-stroke-subtle bg-surface-inset text-fg-secondary'
              }`}
            >
              {summary.id === currentId ? 'Active' : 'Open'}
            </span>
          </a>
        ))}
      </div>
      <p className="mt-4 text-xs leading-6 text-fg-muted">
        The highlighted workspace is the one on screen.
      </p>
      {children}
    </section>
  );
}
