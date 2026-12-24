import { useState } from 'react';
import { api, patchJSON } from '../api';
import type { EventDTO } from '../domain';
import type { PageNotices } from '../modules/panels/usePanel';
import { shrinkPicture } from '../modules/pictures/shrinkPicture';
import { Button } from '../ui/Button';

/** The picture at the top of the public page. It is saved at once, apart from the form. */
export function EventPicturePanel({ event, disabled, notices, onSaved }: { event: EventDTO; disabled: boolean; notices: PageNotices; onSaved: (event: EventDTO) => void }) {
  const [busy, setBusy] = useState(false);
  const locked = busy || disabled;

  async function save(request: () => Promise<EventDTO>, done: string) {
    setBusy(true);
    notices.setError(null);
    notices.setMessage(null);
    try {
      onSaved(await request());
      notices.setMessage(done);
    } catch (caught) {
      notices.setError(caught instanceof Error ? caught.message : 'Unable to save the picture');
    } finally {
      setBusy(false);
    }
  }

  async function upload(file: File) {
    const body = new FormData();
    body.set('image', await shrinkPicture(file), file.name);
    return api<EventDTO>(`/api/events/${event.id}/image`, { method: 'POST', body });
  }

  return (
    <section className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
      <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Public page</p>
      <h2 className="mt-2 text-2xl font-bold text-fg-primary">Picture</h2>
      {event.imageUrl ? <img className="mt-4 max-h-72 w-full rounded-2xl object-contain" src={event.imageUrl} alt="The picture of this show" /> : (
        <p className="mt-2 text-sm leading-6 text-fg-secondary">Add a flyer or a photo. Guests see it at the top of the page and in Discover.</p>
      )}
      <div className="mt-4 flex flex-wrap gap-3">
        {event.canUploadImage ? (
          <label className={`btn-secondary inline-flex items-center justify-center px-5 py-3 text-sm focus-within:outline focus-within:outline-2 focus-within:outline-offset-2 ${locked ? 'opacity-60' : 'cursor-pointer'}`}>
            {busy ? 'Saving…' : event.imageUrl ? 'Replace picture' : 'Choose a picture'}
            <input className="sr-only" type="file" accept="image/jpeg,image/png,image/webp,image/gif" disabled={locked} onChange={(change) => {
              const file = change.target.files?.[0];
              change.target.value = ''; // The same file can be chosen again.
              if (file) void save(() => upload(file), 'The picture is saved');
            }} />
          </label>
        ) : null}
        {event.imageUrl ? <Button variant="ghost" disabled={locked} onClick={() => void save(() => patchJSON<EventDTO>(`/api/events/${event.id}`, { imageUrl: '' }), 'The picture is removed')}>Remove picture</Button> : null}
      </div>
    </section>
  );
}
