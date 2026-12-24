import { useEffect, useState } from 'react';
import type { DevEmailOutboxMessageDTO } from '../domain';
import { formatDateTime } from '../modules/eventEditor/eventEditorModel';
import { loadDevEmailOutbox } from '../modules/workspace/workspaceLoaders';

function extractInviteToken(body: string) {
  return body.match(/\/invite\/([A-Za-z0-9_-]+)/)?.[1] ?? null;
}

function extractTicketCode(body: string) {
  return body.match(/\/tickets\/([A-Za-z0-9_-]+)/)?.[1] ?? null;
}

/** The newest emails of a development server; nothing elsewhere. A new `refresh` value loads them again. */
export function DevEmailOutbox({ refresh }: { refresh: number }) {
  const [emails, setEmails] = useState<DevEmailOutboxMessageDTO[]>([]);

  useEffect(() => {
    let cancelled = false;
    void loadDevEmailOutbox().then((loaded) => {
      if (!cancelled) setEmails([...(loaded ?? [])].sort((a, b) => new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime()).slice(0, 5));
    });
    return () => { cancelled = true; };
  }, [refresh]);

  if (emails.length === 0) return null;

  return (
    <section className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
      <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Dev email outbox</p>
      <p className="mt-2 text-sm leading-6 text-fg-secondary">Development-only mailbox. Shows recent invite and ticket emails, with links where available.</p>

      <div className="mt-4 space-y-3">
        {emails.map((email) => {
          const inviteToken = extractInviteToken(email.body);
          const ticketCode = extractTicketCode(email.body);

          return (
            <article key={email.id} className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4 text-sm">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <p className="font-medium text-fg-primary">{email.subject}</p>
                  <p className="mt-1 text-fg-secondary">To {email.recipientEmail}</p>
                </div>
                <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">{formatDateTime(email.createdAt)}</p>
              </div>

              <p className="mt-3 line-clamp-3 whitespace-pre-wrap text-fg-secondary">{email.body}</p>

              <div className="mt-4 flex flex-wrap gap-2 text-xs uppercase tracking-[0.2em] text-fg-muted">
                <span>{email.relatedType}</span>
                <span>{email.relatedId}</span>
              </div>

              {inviteToken ? (
                <a className="btn-primary mt-4 inline-flex px-3 text-xs" href={`/invite/${inviteToken}`}>
                  Open invite
                </a>
              ) : null}
              {ticketCode ? (
                <a className="btn-secondary mt-4 ml-2 inline-flex px-3 text-xs" href={`/tickets/${ticketCode}`}>
                  Open ticket
                </a>
              ) : null}
            </article>
          );
        })}
      </div>
    </section>
  );
}
