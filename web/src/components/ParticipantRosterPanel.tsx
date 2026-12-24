import { useEffect } from 'react';
import { api } from '../api';
import type { EventParticipantDTO } from '../domain';
import { loadEventEditorParticipants } from '../modules/eventEditor/eventEditorLoaders';
import { formatDateTime } from '../modules/eventEditor/eventEditorModel';
import { usePanel, type PageNotices } from '../modules/panels/usePanel';
import { plainWords } from '../modules/plainWords';

type ParticipantRosterPanelProps = {
  eventId: string;
  notices: PageNotices;
  /** The staffing board offers these people as assignees. */
  onLoaded: (participants: EventParticipantDTO[]) => void;
};

/** The people accepted for an event. Render it with a key that names the event. */
export function ParticipantRosterPanel({ eventId, notices, onLoaded }: ParticipantRosterPanelProps) {
  const { data: participants } = usePanel<EventParticipantDTO[]>({
    load: () => loadEventEditorParticipants(api, eventId),
    loadError: 'Unable to load participant roster',
    notices,
  });

  useEffect(() => { onLoaded(participants ?? []); }, [participants, onLoaded]);

  if (!participants) return null;

  return (
    <section className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
      <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Participant roster</p>
      <h2 className="mt-2 text-2xl font-bold text-fg-primary">Accepted participants</h2>
      <p className="mt-2 text-sm leading-6 text-fg-secondary">Accepted and confirmed applications stay visible here for the private operator team.</p>

      {participants.length > 0 ? (
        <div className="mt-4 space-y-3">
          {participants.map((participant) => (
            <article key={participant.applicationId} className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <p className="text-sm font-semibold text-fg-primary">{participant.applicantName}</p>
                  <p className="mt-1 text-sm text-fg-secondary">{participant.applicantEmail}</p>
                </div>
                <span className="border border-stroke-subtle bg-surface-inset px-3 py-1 text-[0.7rem] font-semibold uppercase tracking-[0.2em] text-fg-primary">
                  {plainWords(participant.status)}
                </span>
              </div>

              <div className="mt-3 flex flex-wrap gap-2 text-[0.7rem] uppercase tracking-[0.2em] text-fg-muted">
                <span className="border border-stroke-subtle bg-surface-inset px-3 py-1">Role {participant.roleName}</span>
                <span className="border border-stroke-subtle bg-surface-inset px-3 py-1">Updated {formatDateTime(participant.updatedAt)}</span>
              </div>
            </article>
          ))}
        </div>
      ) : (
        <p className="mt-4 rounded-2xl border border-dashed border-stroke-subtle bg-surface-inset p-4 text-sm leading-6 text-fg-secondary">No accepted participants yet.</p>
      )}
    </section>
  );
}
