import { useState, type FormEvent, type ReactNode } from 'react';
import { patchJSON, postJSON } from '../api';
import type { ContactDTO } from '../domain';
import { PanelLoading } from './PanelLoading';
import { usePanel, type PageNotices } from '../modules/panels/usePanel';
import { loadWorkspaceContacts } from '../modules/workspace/workspaceLoaders';
import { contactFormFrom, emptyContactForm, parseTagList, sortContacts } from '../modules/workspace/workspaceModel';

type WorkspaceContactsPanelProps = {
  workspaceId: string;
  canManage: boolean;
  notices: PageNotices;
  /** Shown between the contacts and the form. */
  children?: ReactNode;
};

/** The workspace's private contacts. Render it with a key that names the workspace. */
export function WorkspaceContactsPanel({ workspaceId, canManage, notices, children }: WorkspaceContactsPanelProps) {
  const { data: contacts, setData, loading, busy, change } = usePanel<ContactDTO[]>({
    load: () => loadWorkspaceContacts(workspaceId).then(sortContacts),
    loadError: 'Unable to load contacts',
    notices,
  });
  const [form, setForm] = useState(emptyContactForm);
  const [editingId, setEditingId] = useState<string | null>(null);
  const contactsUrl = `/api/workspaces/${workspaceId}/contacts`;

  if (!contacts) return loading ? <PanelLoading title="Contacts" /> : <>{children}</>;

  function resetEditor() {
    setEditingId(null);
    setForm(emptyContactForm());
  }

  function editContact(contact: ContactDTO) {
    setEditingId(contact.id);
    setForm(contactFormFrom(contact));
  }

  function save(submitEvent: FormEvent<HTMLFormElement>) {
    submitEvent.preventDefault();
    const displayName = form.displayName.trim();
    if (!displayName) {
      notices.setError('Enter a contact name before saving it.');
      return;
    }
    const email = form.email.trim();
    const phone = form.phone.trim();
    const payload = { displayName, email: email || undefined, phone: phone || undefined, notes: form.notes.trim(), tags: parseTagList(form.tags) };
    void change('save', {
      request: () => editingId
        ? patchJSON<ContactDTO>(`${contactsUrl}/${editingId}`, { ...payload, clearEmail: !email, clearPhone: !phone })
        : postJSON<ContactDTO>(contactsUrl, payload),
      done: (saved) => {
        setData((current) => sortContacts([...(current ?? []).filter((contact) => contact.id !== saved.id), saved]));
        resetEditor();
      },
      success: (saved) => `Saved ${saved.displayName}.`,
      error: 'Unable to save contact',
    });
  }

  return (
    <section className="space-y-4 rounded-panel border border-stroke-subtle bg-surface-panel p-6">
      <div>
        <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Contacts</p>
        <p className="mt-2 text-sm leading-6 text-fg-secondary">People you work with from one event to the next. Private to the workspace.</p>
      </div>

      {contacts.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-stroke-subtle bg-surface-inset p-5 text-sm text-fg-secondary">
          <p className="font-medium text-fg-primary">No contacts yet. Add the people you would call again.</p>
        </div>
      ) : (
        <div className="space-y-3">
          {contacts.map((contact) => (
            <article key={contact.id} className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <p className="text-lg font-bold text-fg-primary">{contact.displayName}</p>
                  <p className="mt-1 text-sm text-fg-secondary">
                    {[contact.email, contact.phone].filter(Boolean).join(' · ') || 'No contact details'}
                  </p>
                </div>
                {canManage ? (
                  <button className="btn-secondary px-3 py-1 text-xs" type="button" onClick={() => editContact(contact)}>
                    Edit
                  </button>
                ) : null}
              </div>

              {contact.tags.length > 0 ? (
                <div className="mt-3 flex flex-wrap gap-2 text-[0.7rem] uppercase tracking-[0.2em] text-fg-muted">
                  {contact.tags.map((tag) => (
                    <span key={tag} className="border border-stroke-subtle bg-surface-inset px-3 py-1 text-fg-secondary">
                      {tag}
                    </span>
                  ))}
                </div>
              ) : null}

              <p className="mt-3 text-sm leading-6 text-fg-secondary">
                <span className="text-fg-muted">Private note:</span> {contact.notes || 'No private note yet.'}
              </p>
            </article>
          ))}
        </div>
      )}

      {children}

      {canManage ? (
        <form className="space-y-4 rounded-2xl border border-stroke-subtle bg-surface-inset p-4" onSubmit={save}>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">{editingId ? 'Edit contact' : 'Add contact'}</p>
            {editingId ? (
              <button className="btn-secondary px-3 py-1 text-xs" type="button" onClick={resetEditor}>
                Cancel
              </button>
            ) : null}
          </div>
          <label className="block space-y-2 text-sm">
            <span className="text-fg-secondary">Display name</span>
            <input
              className="field py-3"
              value={form.displayName}
              onChange={(event) => setForm((current) => ({ ...current, displayName: event.target.value }))}
              required
            />
          </label>
          <label className="block space-y-2 text-sm">
            <span className="text-fg-secondary">Email</span>
            <input
              className="field py-3"
              type="email"
              value={form.email}
              onChange={(event) => setForm((current) => ({ ...current, email: event.target.value }))}
            />
          </label>
          <label className="block space-y-2 text-sm">
            <span className="text-fg-secondary">Phone</span>
            <input
              className="field py-3"
              value={form.phone}
              onChange={(event) => setForm((current) => ({ ...current, phone: event.target.value }))}
            />
          </label>
          <label className="block space-y-2 text-sm">
            <span className="text-fg-secondary">Tags</span>
            <input
              className="field py-3"
              placeholder="trusted, door"
              value={form.tags}
              onChange={(event) => setForm((current) => ({ ...current, tags: event.target.value }))}
            />
          </label>
          <label className="block space-y-2 text-sm">
            <span className="text-fg-secondary">Notes</span>
            <textarea
              className="field min-h-28 py-3"
              value={form.notes}
              onChange={(event) => setForm((current) => ({ ...current, notes: event.target.value }))}
            />
          </label>
          <button className="btn-primary px-4" type="submit" disabled={busy !== null}>
            {editingId ? 'Save contact' : 'Add contact'}
          </button>
        </form>
      ) : null}
    </section>
  );
}
