import { useState } from 'react';
import { api, postJSON } from '../api';
import type { CancellationAudienceDTO, CancellationEmailDTO } from '../domain';
import { usePanel, type PageNotices } from '../modules/panels/usePanel';
import { Button } from '../ui/Button';

function count(people: number, one: string, many: string) {
  return `${people} ${people === 1 ? one : many}`;
}

/** What became of the emails to one group, or nothing when none were asked for. */
function Outcome({ name, audience: { toSend, waiting, held, sent, failed } }: { name: string; audience: CancellationAudienceDTO }) {
  const parts = [
    sent ? `${sent} sent` : '',
    waiting ? `${waiting} waiting to be sent` : '',
    held ? `${held} not sent, because this site does not send email` : '',
    failed.length ? `${failed.length} may not have arrived` : '',
  ].filter(Boolean);
  if (!parts.length) return null;
  return (
    <div>
      <p><span className="font-semibold text-fg-primary">{name}:</span> {parts.join(', ')}{toSend ? `, ${toSend} not emailed yet` : ''}.</p>
      {failed.length ? <p className="[overflow-wrap:anywhere]">Tell these people another way: {failed.join(', ')}</p> : null}
    </div>
  );
}

function Message({ to, audience: { toSend, subject, body } }: { to: string; audience: CancellationAudienceDTO }) {
  if (!toSend) return null;
  return (
    <div className="mt-3 rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
      <p className="text-fg-muted">To {to}</p>
      <p className="mt-1 font-semibold text-fg-primary [overflow-wrap:anywhere]">{subject}</p>
      <p className="mt-1 whitespace-pre-wrap [overflow-wrap:anywhere]">{body}</p>
    </div>
  );
}

/** Emails the guests and crew of a cancelled show, once its owner has read the messages and confirmed. */
export function CancellationEmailPanel({ eventId, notices }: { eventId: string; notices: PageNotices }) {
  const path = `/api/events/${eventId}/cancellation-email`;
  const { data, setData, busy, change } = usePanel<CancellationEmailDTO>({
    load: () => api<CancellationEmailDTO>(path),
    loadError: 'Unable to load the emails about the cancellation',
    notices,
  });
  const [confirming, setConfirming] = useState(false);
  if (!data) return null;

  const guests = count(data.guests.toSend, 'guest', 'guests');
  const crew = count(data.crew.toSend, 'crew member', 'crew members');
  const people = [data.guests.toSend ? guests : '', data.crew.toSend ? crew : ''].filter(Boolean).join(' and ');
  const total = data.guests.toSend + data.crew.toSend;
  const asked = [data.guests, data.crew].some(({ waiting, held, sent, failed }) => waiting + held + sent + failed.length > 0);

  function send() {
    void change('send', {
      request: () => postJSON<CancellationEmailDTO>(path, {}),
      done: (latest) => {
        setData(() => latest);
        notices.setMessage(latest.guests.held + latest.crew.held ? 'This site does not send email, so nobody was told.' : 'The emails are on their way.');
      },
      error: 'We do not know whether the emails were made. You can send them again: nobody gets two.',
    });
    setConfirming(false);
  }

  function check() {
    void change('check', { request: () => api<CancellationEmailDTO>(path), done: (latest) => setData(() => latest), error: 'Unable to check the emails' });
  }

  return (
    <section className="rounded-panel border border-stroke-subtle bg-surface-panel p-6 text-sm leading-6 text-fg-secondary">
      <h2 className="text-2xl font-bold text-fg-primary">Tell your guests and crew</h2>
      <div className="mt-2 space-y-2">
        <Outcome name="Guests" audience={data.guests} />
        <Outcome name="Crew" audience={data.crew} />
        {total ? <p>{asked ? 'You can email the people who were not told yet.' : 'Nobody has been emailed about the cancellation yet.'}</p>
          : asked ? null : <p>Nobody has a ticket or is on the crew, so there is nobody to email.</p>}
      </div>
      {confirming && total ? (
        <div role="group" aria-label="Email about the cancellation" className="mt-3 border-t border-stroke-subtle pt-3">
          <p className="text-fg-primary">Email {people}? Each person gets one email, and you cannot take it back.</p>
          <Message to={guests} audience={data.guests} />
          <Message to={crew} audience={data.crew} />
          <div className="mt-3 flex flex-wrap gap-3">
            <Button disabled={busy !== null} onClick={send}>Send {count(total, 'email', 'emails')}</Button>
            <Button variant="ghost" autoFocus onClick={() => setConfirming(false)}>Do not send</Button>
          </div>
        </div>
      ) : (
        <div className="mt-3 flex flex-wrap gap-3">
          {total ? <Button variant="secondary" busy={busy === 'send'} disabled={busy !== null} onClick={() => setConfirming(true)}>{busy === 'send' ? 'Sending…' : `Email ${people}…`}</Button> : null}
          {data.guests.waiting + data.crew.waiting ? <Button variant="ghost" busy={busy === 'check'} disabled={busy !== null} onClick={check}>{busy === 'check' ? 'Checking…' : 'Check again'}</Button> : null}
        </div>
      )}
    </section>
  );
}
