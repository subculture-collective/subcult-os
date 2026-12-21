import { useState, type FormEvent } from 'react';
import { api, postJSON } from '../api';
import type { EventDTO, EventTemplateDTO } from '../domain';
import { loadEventEditorTemplates } from '../modules/eventEditor/eventEditorLoaders';
import { sortTemplates, ticketPriceInCents, type FormState } from '../modules/eventEditor/eventEditorModel';
import { isDraftEvent } from '../modules/eventLifecycle/eventLifecycle';
import { usePanel, type PageNotices } from '../modules/panels/usePanel';

type EventTemplatesPanelProps = {
  event: EventDTO;
  /** The event form as it stands, saved or not: a new template copies it. */
  form: FormState;
  notices: PageNotices;
  onApplied: (event: EventDTO) => void;
};

/**
 * Saves an event as a template, and applies one to a draft. Render it with a key
 * that names the event and says whether it is a draft.
 */
export function EventTemplatesPanel({ event, form, notices, onApplied }: EventTemplatesPanelProps) {
  const draft = isDraftEvent(event.status);
  const [selected, setSelected] = useState('');
  const { data: templates, setData, denied, loading, busy, change } = usePanel<EventTemplateDTO[]>({
    load: async () => {
      if (!draft) return null;
      const loaded = await loadEventEditorTemplates(api, event.workspaceId);
      setSelected((current) => current || loaded[0]?.id || '');
      return loaded;
    },
    loadError: 'Unable to load event templates',
    notices,
  });

  if (denied) return null;

  function apply(submitEvent: FormEvent<HTMLFormElement>) {
    submitEvent.preventDefault();
    if (!selected) {
      notices.setError('Select a template before applying it.');
      return;
    }
    void change('apply', {
      request: () => postJSON<EventDTO>(`/api/events/${event.id}/apply-template`, { templateId: selected }),
      done: (updated) => {
        onApplied(updated);
        notices.setMessage('Template applied');
      },
      error: 'Unable to apply template',
    });
  }

  function saveFromEvent() {
    const title = form.title.trim() || event.title;
    void change('save', {
      request: async () => postJSON<EventTemplateDTO>(`/api/workspaces/${event.workspaceId}/event-templates`, {
        name: `${title} template`,
        title,
        publicDescription: form.publicDescription.trim(),
        locationDisplay: form.locationDisplay.trim(),
        ticketAllocation: Number(form.ticketAllocation),
        pricingMode: form.pricingMode,
        ticketPriceCents: ticketPriceInCents(form),
        ticketCurrency: 'usd',
        privateNotes: '',
      }),
      done: (created) => {
        setData((current) => sortTemplates([...(current ?? []), created]));
        notices.setMessage(`Saved ${created.name} as a template`);
      },
      error: 'Unable to save template from event',
    });
  }

  return (
    <section className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
      <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Event templates</p>
      <h2 className="mt-2 text-2xl font-bold text-fg-primary">Private template tools</h2>
      <p className="mt-2 text-sm leading-6 text-fg-secondary">Template notes stay inside this private editor panel. Save the current event as a template or apply a saved one while the event is still a draft.</p>

      {draft ? (
        <>
          <form className="mt-4 space-y-4 rounded-2xl border border-stroke-subtle bg-surface-inset p-4" onSubmit={apply}>
            <label className="block space-y-2 text-sm">
              <span className="text-fg-secondary">Template</span>
              <select
                className="field py-3"
                value={selected}
                onChange={(selectEvent) => setSelected(selectEvent.target.value)}
                disabled={busy !== null}
              >
                <option value="">Select a template</option>
                {(templates ?? []).map((template) => (
                  <option key={template.id} value={template.id}>
                    {template.name} · {template.title}
                  </option>
                ))}
              </select>
            </label>

            <button className="btn-primary px-4" type="submit" disabled={busy !== null || !selected}>
              {busy === 'apply' ? 'Applying…' : 'Apply template'}
            </button>
          </form>

          {loading ? (
            <p className="mt-4 rounded-2xl border border-stroke-subtle bg-surface-inset p-4 text-sm leading-6 text-fg-secondary">Loading templates…</p>
          ) : !templates ? null : templates.length === 0 ? (
            <p className="mt-4 rounded-2xl border border-dashed border-stroke-subtle bg-surface-inset p-4 text-sm leading-6 text-fg-secondary">No saved templates yet.</p>
          ) : (
            <div className="mt-4 space-y-3">
              {templates.map((template) => (
                <article key={template.id} className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div>
                      <p className="text-sm font-semibold text-fg-primary">{template.name}</p>
                      <p className="mt-1 text-sm text-fg-secondary">{template.title}</p>
                    </div>
                    <span className="border border-stroke-subtle bg-surface-inset px-3 py-1 text-[0.7rem] font-semibold uppercase tracking-[0.2em] text-fg-primary">
                      {template.pricingMode === 'free' ? 'Free' : `${template.ticketPriceCents / 100} USD`}
                    </span>
                  </div>

                  <div className="mt-3 flex flex-wrap gap-2 text-[0.7rem] uppercase tracking-[0.2em] text-fg-muted">
                    <span className="border border-stroke-subtle bg-surface-inset px-3 py-1">{template.locationDisplay || 'No location set'}</span>
                    <span className="border border-stroke-subtle bg-surface-inset px-3 py-1">{template.ticketAllocation} tickets</span>
                  </div>

                  <p className="mt-3 text-sm leading-6 text-fg-secondary">
                    <span className="text-fg-muted">Private note:</span> {template.privateNotes || 'No private note yet.'}
                  </p>
                </article>
              ))}
            </div>
          )}
        </>
      ) : null}

      <button
        className="btn-primary mt-4 px-4"
        type="button"
        onClick={() => saveFromEvent()}
        disabled={busy !== null}
      >
        {busy === 'save' ? 'Saving…' : 'Save as template'}
      </button>
    </section>
  );
}
