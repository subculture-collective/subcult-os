import { useEffect, useId, useState } from 'react';
import type { FormEvent } from 'react';
import { api, patchJSON, postJSON } from '../api';
import type { AnnouncementDTO, AnnouncementPreviewDTO } from '../domain';
import { announcementOutcome, announcementStatusLabel, isOverdue } from '../modules/announcements/announcementStatus';
import { formatShowTime, readInputValue, toInputValue, typedTimesNote } from '../modules/showTime/showTime';
import { Button } from '../ui/Button';
import { ConfirmAction } from '../ui/ConfirmAction';
import { Notice } from '../ui/Notice';

export type AnnouncementText = Pick<AnnouncementDTO, 'subject' | 'body'>;

interface AnnouncementFormProps {
  saved?: AnnouncementText;
  busy: boolean;
  onSave: (text: AnnouncementText) => Promise<boolean>;
  onKeep?: () => void;
}

export function AnnouncementForm({ saved, busy, onSave, onKeep }: AnnouncementFormProps) {
  const id = useId();
  const [subject, setSubject] = useState(saved?.subject ?? '');
  const [body, setBody] = useState(saved?.body ?? '');

  async function save(event: FormEvent) {
    event.preventDefault();
    if (await onSave({ subject, body }) && !saved) { setSubject(''); setBody(''); }
  }

  return (
    <form className="space-y-4" onSubmit={(event) => void save(event)}>
      <label className="block text-sm"><span>Subject</span>
        <input className="field mt-2 py-3" required maxLength={150} value={subject} disabled={busy} onChange={(event) => setSubject(event.target.value)} />
      </label>
      <label className="block text-sm"><span>Text</span>
        <textarea className="field mt-2 min-h-48 py-3" required maxLength={10000} aria-describedby={`${id}-text`} value={body} disabled={busy} onChange={(event) => setBody(event.target.value)} />
      </label>
      <p id={`${id}-text`} className="text-sm leading-6 text-fg-secondary">
        The email is plain text. Paste links as they are. A line at the end says who writes and has a link to stop these emails. If you advertise something, add your postal address: the US and other countries require it.
      </p>
      <div className="flex flex-wrap gap-3">
        <Button type="submit" busy={busy}>{saved ? 'Save changes' : 'Save draft'}</Button>
        {onKeep ? <Button variant="ghost" disabled={busy} onClick={onKeep}>Discard changes</Button> : null}
      </div>
    </form>
  );
}

const people = (count: number) => `${count} ${count === 1 ? 'person' : 'people'}`;

/** Who would get an announcement at this moment. */
function Audience({ path }: { path: string }) {
  const [preview, setPreview] = useState<AnnouncementPreviewDTO | null>(null);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    let shown = true;
    api<AnnouncementPreviewDTO>(`${path}/preview`).then((next) => { if (shown) setPreview(next); }, () => { if (shown) setFailed(true); });
    return () => { shown = false; };
  }, [path]);
  if (failed) return <p>It is not known how many people get it. The list could not be loaded.</p>;
  if (!preview) return <p>Counting the people who get it…</p>;
  return <>
    <p>{preview.recipientCount ? `If it went out now, ${people(preview.recipientCount)} would get it.` : 'Nobody has confirmed yet, so nobody would get it now.'} What counts is the list at the time it goes out.</p>
    {preview.withheldCount ? <p>{people(preview.withheldCount)} confirmed but would not get it, because the address refuses email or the connected list does not accept their confirmation.</p> : null}
    {preview.deliveryPath === 'listmonk' && !preview.listmonkConfigured ? <Notice tone="warning">It goes through listmonk, which is not set up on this site. The emails wait until it is.</Notice> : null}
  </>;
}

interface AnnouncementCardProps {
  announcement: AnnouncementDTO;
  /** The address of this announcement in the API. */
  path: string;
  busy: boolean;
  run: (write: () => Promise<unknown>, done: string) => Promise<boolean>;
}

/** One announcement. The page gives it a new key when it changes, which closes its questions. */
export function AnnouncementCard({ announcement, path, busy, run }: AnnouncementCardProps) {
  const id = useId();
  const [editing, setEditing] = useState(false);
  const [time, setTime] = useState(announcement.scheduledFor ? toInputValue(announcement.scheduledFor, undefined) : '');
  const draft = announcement.status === 'draft';
  const open = draft || announcement.status === 'scheduled';
  let sendAt = '';
  let refusal = '';
  try {
    if (time) sendAt = readInputValue(time, announcement.scheduledFor, undefined);
  } catch (caught) {
    refusal = caught instanceof Error ? caught.message : 'Choose a valid local date and time.';
  }
  const when = announcement.status === 'dispatched' ? announcement.dispatchedAt : announcement.status === 'cancelled' ? announcement.cancelledAt : announcement.scheduledFor;

  return (
    <article className="min-w-0 space-y-4 border border-stroke-subtle bg-surface-inset p-4 [overflow-wrap:anywhere]" aria-labelledby={`${id}-subject`}>
      <div>
        <h3 id={`${id}-subject`} className="text-lg font-semibold">{announcement.subject}</h3>
        <p className="mt-1 text-sm text-fg-secondary first-letter:uppercase">
          {announcementStatusLabel(announcement)}{when ? `, ${formatShowTime(when, undefined)}` : ''}
        </p>
        {announcement.status === 'dispatched' ? <p className="mt-1 text-sm">{announcementOutcome(announcement)}</p> : null}
      </div>
      {isOverdue(announcement) ? <Notice tone="warning">This has not gone out on time. The site keeps trying. If it stays like this, tell the person who runs the site.</Notice> : null}
      {editing ? (
        <AnnouncementForm saved={announcement} busy={busy} onKeep={() => setEditing(false)} onSave={(text) => run(() => patchJSON(path, text), 'Draft saved.')} />
      ) : <>
        <details open={draft}>
          <summary className="cursor-pointer text-sm">Text</summary>
          <p className="mt-2 whitespace-pre-wrap text-sm leading-6">{announcement.body}</p>
        </details>
        {open ? <div className="space-y-4">
          <div>
            <label className="block text-sm"><span>Goes out on</span>
              <input type="datetime-local" className="field mt-2 py-3" aria-describedby={`${id}-time`} value={time} disabled={busy} onChange={(event) => setTime(event.target.value)} />
            </label>
            <p id={`${id}-time`} className="mt-2 text-sm text-fg-secondary">{typedTimesNote(undefined)}</p>
            {refusal ? <p role="alert" className="mt-2 text-sm text-status-danger">{refusal}</p> : null}
          </div>
          <div className="flex flex-wrap items-start gap-3">
            <ConfirmAction
              action={draft ? 'Schedule' : 'Change the time'}
              question={<><p>{sendAt ? `“${announcement.subject}” goes out on ${formatShowTime(sendAt, undefined)}.` : 'Choose when it goes out.'}{draft ? ' You cannot change the text after this.' : ''}</p><Audience path={path} /></>}
              keep={draft ? 'Not yet' : 'Keep the time'}
              opening={draft ? 'primary' : 'secondary'}
              disabled={busy || !sendAt || sendAt === announcement.scheduledFor}
              onConfirm={() => void run(() => postJSON(`${path}/schedule`, { scheduledFor: sendAt }), `It goes out on ${formatShowTime(sendAt, undefined)}.`)}
            />
            {draft ? <Button variant="secondary" disabled={busy} onClick={() => setEditing(true)}>Edit the text</Button> : null}
            <ConfirmAction
              action={draft ? 'Drop this draft' : 'Cancel this announcement'}
              question={<p>{draft ? 'It moves to the cancelled ones. You cannot bring it back.' : 'Nobody gets it. You cannot schedule it again.'}</p>}
              keep="Keep it"
              confirming="danger"
              disabled={busy}
              onConfirm={() => void run(() => postJSON(`${path}/cancel`, {}), draft ? 'Draft dropped.' : 'Announcement cancelled. Nobody gets it.')}
            />
          </div>
        </div> : null}
      </>}
    </article>
  );
}
