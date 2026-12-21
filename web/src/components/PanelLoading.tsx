/** Holds a panel's place on the page while its first data loads. */
export function PanelLoading({ title }: { title: string }) {
  return (
    <section className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
      <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">{title}</p>
      <p className="mt-2 text-sm leading-6 text-fg-secondary">Loading…</p>
    </section>
  );
}
