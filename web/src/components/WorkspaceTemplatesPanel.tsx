import { useState, type FormEvent } from 'react';
import { deleteJSON, patchJSON, postJSON } from '../api';
import type { EventTemplateDTO } from '../domain';
import { ticketPriceError, ticketPriceInCents } from '../modules/eventEditor/eventEditorModel';
import { PanelLoading } from './PanelLoading';
import { usePanel, type PageNotices } from '../modules/panels/usePanel';
import { loadWorkspaceTemplates } from '../modules/workspace/workspaceLoaders';
import { emptyTemplateForm, sortTemplates, templateFormFrom, templatePricingLabel, type TemplateFormState } from '../modules/workspace/workspaceModel';
import { MoneyField } from './MoneyField';

type WorkspaceTemplatesPanelProps = {
  workspaceId: string;
  canManage: boolean;
  notices: PageNotices;
};

/** Saved event setups. Render it with a key that names the workspace. */
export function WorkspaceTemplatesPanel({ workspaceId, canManage, notices }: WorkspaceTemplatesPanelProps) {
  // Its own messages show below its form; only errors go to the top of the page.
  const [notice, setNotice] = useState<string | null>(null);
  const { data: templates, setData, loading, busy, change } = usePanel<EventTemplateDTO[]>({
    load: () => loadWorkspaceTemplates(workspaceId).then(sortTemplates),
    loadError: 'Unable to load event templates',
    notices: { setError: notices.setError, setMessage: setNotice },
  });
  const [form, setForm] = useState<TemplateFormState>(emptyTemplateForm);
  const [editingId, setEditingId] = useState<string | null>(null);
  const templatesUrl = `/api/workspaces/${workspaceId}/event-templates`;

  if (!templates) return loading ? <PanelLoading title="Event templates" /> : null;

  function resetEditor() {
    setEditingId(null);
    setForm(emptyTemplateForm());
  }

  function editTemplate(template: EventTemplateDTO) {
    setEditingId(template.id);
    setForm(templateFormFrom(template));
    setNotice(null);
  }

  function save(submitEvent: FormEvent<HTMLFormElement>) {
    submitEvent.preventDefault();
    const name = form.name.trim();
    const title = form.title.trim();
    if (!name || !title) {
      notices.setError('Enter a template name and title before saving it.');
      return;
    }
    const ticketAllocation = Number(form.ticketAllocation);
    if (!Number.isInteger(ticketAllocation) || ticketAllocation < 0) {
      notices.setError('Ticket allocation must be zero or greater.');
      return;
    }
    const priceError = form.pricingMode === 'fixed' ? ticketPriceError(form.ticketPriceDollars) : null;
    if (priceError) {
      notices.setError(priceError);
      return;
    }
    const payload = {
      name,
      title,
      publicDescription: form.publicDescription.trim(),
      locationDisplay: form.locationDisplay.trim(),
      ticketAllocation,
      pricingMode: form.pricingMode,
      ticketPriceCents: ticketPriceInCents(form),
      ticketCurrency: 'usd',
      privateNotes: form.privateNotes.trim(),
    };
    void change('save', {
      request: () => editingId
        ? patchJSON<EventTemplateDTO>(`${templatesUrl}/${editingId}`, payload)
        : postJSON<EventTemplateDTO>(templatesUrl, payload),
      done: (saved) => {
        setData((current) => sortTemplates([...(current ?? []).filter((template) => template.id !== saved.id), saved]));
        setNotice(`${editingId ? 'Updated' : 'Created'} ${saved.name}.`);
        resetEditor();
      },
      error: 'Unable to save template',
    });
  }

  function remove(template: EventTemplateDTO) {
    void change(template.id, {
      request: () => deleteJSON(`${templatesUrl}/${template.id}`),
      done: () => {
        setData((current) => (current ?? []).filter((kept) => kept.id !== template.id));
        if (editingId === template.id) resetEditor();
        setNotice('Template deleted.');
      },
      error: 'Unable to delete template',
    });
  }

  return (
    <section className="space-y-4 rounded-panel border border-stroke-subtle bg-surface-panel p-6">
      <div>
        <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Event templates</p>
        <p className="mt-2 text-sm leading-6 text-fg-secondary">Saved setups for events you run more than once. Private to the workspace.</p>
      </div>

      {templates.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-stroke-subtle bg-surface-inset p-5 text-sm text-fg-secondary">
          <p className="font-medium text-fg-primary">No templates yet.</p>
          <p className="mt-1">Save one from an event or create a new template below.</p>
        </div>
      ) : (
        <div className="space-y-3">
          {templates.map((template) => (
            <article key={template.id} className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <p className="text-lg font-bold text-fg-primary">{template.name}</p>
                  <p className="mt-1 text-sm text-fg-secondary">{template.title}</p>
                </div>

                {canManage ? (
                  <div className="flex flex-wrap gap-2 text-xs uppercase tracking-[0.2em]">
                    <button
                      className="btn-secondary px-3 py-1"
                      type="button"
                      onClick={() => editTemplate(template)}
                    >
                      Edit
                    </button>
                    <button
                      className="btn-danger px-3 text-sm"
                      type="button"
                      onClick={() => remove(template)}
                      disabled={busy !== null}
                    >
                      {busy === template.id ? 'Deleting…' : 'Delete'}
                    </button>
                  </div>
                ) : null}
              </div>

              <div className="mt-3 flex flex-wrap gap-2 text-[0.7rem] uppercase tracking-[0.2em] text-fg-muted">
                <span className="border border-stroke-subtle bg-surface-inset px-3 py-1">{template.locationDisplay || 'No location set'}</span>
                <span className="border border-stroke-subtle bg-surface-inset px-3 py-1">{templatePricingLabel(template)}</span>
                <span className="border border-stroke-subtle bg-surface-inset px-3 py-1">{template.ticketAllocation} tickets</span>
              </div>

              <p className="mt-3 text-sm leading-6 text-fg-secondary">
                <span className="text-fg-muted">Private note:</span> {template.privateNotes || 'No private note yet.'}
              </p>

              {template.publicDescription ? <p className="mt-3 text-sm leading-6 text-fg-secondary">{template.publicDescription}</p> : null}
            </article>
          ))}
        </div>
      )}

      {canManage ? (
        <form className="space-y-4 rounded-2xl border border-stroke-subtle bg-surface-inset p-4" onSubmit={save}>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">{editingId ? 'Edit template' : 'Add template'}</p>
            {editingId ? (
              <button className="btn-secondary px-3 py-1 text-xs" type="button" onClick={resetEditor}>
                Cancel
              </button>
            ) : null}
          </div>

          <label className="block space-y-2 text-sm">
            <span className="text-fg-secondary">Name</span>
            <input
              className="field py-3"
              value={form.name}
              onChange={(event) => setForm((current) => ({ ...current, name: event.target.value }))}
              required
            />
          </label>

          <label className="block space-y-2 text-sm">
            <span className="text-fg-secondary">Title</span>
            <input
              className="field py-3"
              value={form.title}
              onChange={(event) => setForm((current) => ({ ...current, title: event.target.value }))}
              required
            />
          </label>

          <label className="block space-y-2 text-sm">
            <span className="text-fg-secondary">Location</span>
            <input
              className="field py-3"
              value={form.locationDisplay}
              onChange={(event) => setForm((current) => ({ ...current, locationDisplay: event.target.value }))}
            />
          </label>

          <label className="block space-y-2 text-sm">
            <span className="text-fg-secondary">Public description</span>
            <textarea
              className="field min-h-28 py-3"
              value={form.publicDescription}
              onChange={(event) => setForm((current) => ({ ...current, publicDescription: event.target.value }))}
            />
          </label>

          <label className="block space-y-2 text-sm">
            <span className="text-fg-secondary">Ticket allocation</span>
            <input
              className="field py-3"
              type="number"
              min="0"
              step="1"
              required
              value={form.ticketAllocation}
              onChange={(event) => setForm((current) => ({ ...current, ticketAllocation: event.target.value }))}
            />
          </label>

          <fieldset className="border border-stroke-subtle bg-surface-inset p-4">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div>
                <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Pricing</p>
                <h2 className="mt-2 text-lg font-bold text-fg-primary">Free or fixed paid tickets</h2>
              </div>
              <span className="border border-stroke-subtle bg-surface-inset px-3 py-1 text-[0.7rem] font-semibold uppercase tracking-[0.2em] text-fg-secondary">
                USD only
              </span>
            </div>

            <div className="mt-4 grid grid-cols-[repeat(auto-fit,minmax(min(13rem,100%),1fr))] gap-3">
              <label className={`cursor-pointer rounded-2xl border p-4 transition focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-stroke-focus ${form.pricingMode === 'free' ? 'border-action-primary bg-surface-panel text-fg-primary ring-1 ring-action-primary' : 'border-stroke-subtle bg-surface-inset text-fg-secondary hover:border-stroke-strong'}`}>
                <input
                  className="sr-only"
                  type="radio"
                  name="templatePricingMode"
                  value="free"
                  checked={form.pricingMode === 'free'}
                  onChange={() => setForm((current) => ({ ...current, pricingMode: 'free', ticketPriceDollars: '0.00' }))}
                />
                <p className="text-sm font-semibold">Free reservation</p>
                <p className="mt-1 text-sm leading-6 text-current/80">Use this for no-cost plans.</p>
              </label>

              <label className={`cursor-pointer rounded-2xl border p-4 transition focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-stroke-focus ${form.pricingMode === 'fixed' ? 'border-action-primary bg-surface-panel text-fg-primary ring-1 ring-action-primary' : 'border-stroke-subtle bg-surface-inset text-fg-secondary hover:border-stroke-strong'}`}>
                <input
                  className="sr-only"
                  type="radio"
                  name="templatePricingMode"
                  value="fixed"
                  checked={form.pricingMode === 'fixed'}
                  onChange={() => setForm((current) => ({ ...current, pricingMode: 'fixed' }))}
                />
                <p className="text-sm font-semibold">Fixed paid ticket</p>
                <p className="mt-1 text-sm leading-6 text-current/80">Use a saved USD price for paid plans.</p>
              </label>
            </div>

            {form.pricingMode === 'fixed' ? (
              <MoneyField
                className="mt-4"
                label="Price in USD"
                value={form.ticketPriceDollars}
                onChange={(ticketPriceDollars) => setForm((current) => ({ ...current, ticketPriceDollars }))}
                error={ticketPriceError(form.ticketPriceDollars)}
              />
            ) : null}
          </fieldset>

          <label className="block space-y-2 text-sm">
            <span className="text-fg-secondary">Private notes</span>
            <textarea
              className="field min-h-32 py-3"
              value={form.privateNotes}
              onChange={(event) => setForm((current) => ({ ...current, privateNotes: event.target.value }))}
              placeholder="Run-of-show notes stay private."
            />
          </label>

          <button className="btn-primary px-4" type="submit" disabled={busy !== null}>
            {busy === 'save' ? 'Saving…' : editingId ? 'Save template' : 'Add template'}
          </button>

          {notice ? <p role="status" className="rounded-2xl border border-status-success/20 bg-status-surface-success px-4 py-3 text-sm text-status-success">{notice}</p> : null}
        </form>
      ) : null}
    </section>
  );
}
