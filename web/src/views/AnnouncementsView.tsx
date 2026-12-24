import { useEffect, useRef, useState } from 'react';
import { api, postJSON } from '../api';
import { AnnouncementAudience } from '../components/AnnouncementAudience';
import { AnnouncementCard, AnnouncementForm } from '../components/AnnouncementCard';
import type { AnnouncementDTO, ConsentGrantDTO } from '../domain';
import { ActionNotice } from '../ui/ActionNotice';

function said(caught: unknown) {
  return caught instanceof Error ? caught.message : 'The page could not be loaded. Try again.';
}

/** Emails that a workspace writes to the people who asked for them. */
export function AnnouncementsView({ workspaceId }: { workspaceId: string }) {
  const path = `/api/workspaces/${encodeURIComponent(workspaceId)}`;
  const [announcements, setAnnouncements] = useState<AnnouncementDTO[] | null>(null);
  const [grants, setGrants] = useState<ConsentGrantDTO[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [message, setMessage] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const reads = useRef(0);

  async function load() {
    const read = ++reads.current;
    try {
      const [nextAnnouncements, nextGrants] = await Promise.all([api<AnnouncementDTO[]>(`${path}/announcements`), api<ConsentGrantDTO[]>(`${path}/consent-grants`)]);
      if (read !== reads.current) return;
      setAnnouncements(nextAnnouncements);
      setGrants(nextGrants);
    } catch (caught) {
      // What the last action said matters more.
      if (read === reads.current) setError((shown) => shown ?? said(caught));
    }
  }

  useEffect(() => {
    void load();
    return () => { reads.current += 1; };
  }, [path]);

  async function run(write: () => Promise<unknown>, done: string) {
    setBusy(true);
    setError(null);
    setMessage(null);
    let saved = false;
    try {
      await write();
      saved = true;
      setMessage(done);
    } catch (caught) {
      setError(said(caught));
    }
    await load();
    setBusy(false);
    return saved;
  }

  const cards = (statuses: AnnouncementDTO['status'][]) => (announcements ?? []).filter((announcement) => statuses.includes(announcement.status)).map((announcement) => (
    <AnnouncementCard key={`${announcement.id}:${announcement.updatedAt}`} announcement={announcement} path={`${path}/announcements/${announcement.id}`} busy={busy} run={run} />
  ));
  const open = cards(['draft', 'scheduled', 'dispatching']);
  const sent = cards(['dispatched']);
  const cancelled = cards(['cancelled']);

  return (
    <main className="mx-auto max-w-4xl space-y-6 px-4 py-10 text-fg-primary">
      <header className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
        <a className="text-sm text-fg-secondary underline underline-offset-4" href={`/workspace?workspaceId=${encodeURIComponent(workspaceId)}`}>Back to workspace</a>
        <h1 className="mt-5 text-3xl font-bold">Announcements</h1>
        <p className="mt-2 max-w-2xl text-fg-secondary">Write to the people who asked for news about your shows. Every email has a link to stop them.</p>
        <a className="mt-3 inline-block text-sm underline underline-offset-4" href={`/workspace/${encodeURIComponent(workspaceId)}/announcement-channels`}>Use Backline or listmonk</a>
      </header>
      <ActionNotice error={error} message={message} onDismiss={() => { setError(null); setMessage(null); }} />
      {announcements && grants ? <>
        <AnnouncementAudience path={path} grants={grants} busy={busy} run={run} />
        <section aria-labelledby="write-title" className="space-y-4 rounded-panel border border-stroke-subtle bg-surface-panel p-6">
          <h2 id="write-title" className="text-xl font-bold">Write one</h2>
          <AnnouncementForm busy={busy} onSave={(text) => run(() => postJSON(`${path}/announcements`, text), 'Draft saved. Choose below when it goes out.')} />
        </section>
        <section aria-labelledby="open-title" className="space-y-4 rounded-panel border border-stroke-subtle bg-surface-panel p-6">
          <h2 id="open-title" className="text-xl font-bold">Drafts and scheduled</h2>
          {open.length ? open : <p className="text-fg-secondary">None.</p>}
        </section>
        {sent.length ? <section aria-labelledby="sent-title" className="space-y-4 rounded-panel border border-stroke-subtle bg-surface-panel p-6">
          <h2 id="sent-title" className="text-xl font-bold">Sent</h2>
          {sent}
        </section> : null}
        {cancelled.length ? <details className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
          <summary className="cursor-pointer">Cancelled ({cancelled.length})</summary>
          <div className="mt-4 space-y-4">{cancelled}</div>
        </details> : null}
      </> : error ? null : <p>Loading…</p>}
    </main>
  );
}
