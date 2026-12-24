/** Says why the people who run the site have blocked this workspace, and what still works. */
export function BlockedWorkspaceNotice({ reason }: { reason: string }) {
  return (
    <section aria-label="Blocked workspace" className="rounded-2xl border border-status-danger/20 bg-status-surface-danger px-4 py-3 text-sm leading-6 text-status-danger">
      <p className="font-semibold">The people who run this site have blocked this workspace.</p>
      <p className="mt-1">Its public pages are hidden, also those of shows published from now on. It cannot invite anyone or send announcements. Tickets that guests already have stay valid. Check-in, refunds and cancelling a show still work.</p>
      <p className="mt-1 whitespace-pre-wrap [overflow-wrap:anywhere]">Reason: {reason}</p>
    </section>
  );
}
