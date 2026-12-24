import { useState, type FormEvent } from 'react';
import { postJSON } from '../api';
import type { EventDTO, WorkspaceArchiveSummaryDTO, WorkspaceDTO } from '../domain';
import { isClosedEvent, isDraftEvent, isPublishedEvent } from '../modules/eventLifecycle/eventLifecycle';
import { usePanel, type PageNotices } from '../modules/panels/usePanel';
import { formatShowTime } from '../modules/showTime/showTime';
import { canPlanEvents, canPublishEvents, canWorkDoor } from '../modules/workspace/memberAuthority';
import { loadWorkspaceArchives } from '../modules/workspace/workspaceLoaders';
import {
  archiveLearningLoopCopy,
  eventCountLabel,
  eventStatusLabel,
  eventStatusSummary,
  eventStatusSurface,
  eventStatusTone,
  getRequestedArchiveQuery,
  staffingStatusCopy,
} from '../modules/workspace/workspaceModel';
import { PanelLoading } from './PanelLoading';

type WorkspaceEventsPanelProps = {
  workspace: Pick<WorkspaceDTO, 'id' | 'role'>;
  events: EventDTO[];
  onSeeded: (draft: EventDTO) => void;
  notices: PageNotices;
};

/**
 * The events, and for coordinators the archive of past ones. They are one panel
 * because either can seed the next draft, and both show the result. Render it
 * with a key that names the workspace.
 */
export function WorkspaceEventsPanel({ workspace, events, onSeeded, notices }: WorkspaceEventsPanelProps) {
  const owner = workspace.role === 'owner';
  const coordinator = canPlanEvents(workspace.role);
  const [query, setQuery] = useState(() => getRequestedArchiveQuery().trim());
  const { data: archives, setData, loading, busy, change } = usePanel<WorkspaceArchiveSummaryDTO[]>({
    load: () => coordinator ? loadWorkspaceArchives(workspace.id, query.trim()) : Promise.resolve(null),
    loadError: 'Unable to load archives',
    notices,
  });
  const normalizedQuery = query.trim();
  const archiveByEventId = new Map((archives ?? []).map((archive) => [archive.eventId, archive] as const));
  const orderedArchives = [...(archives ?? [])].sort(
    (left, right) => new Date(right.startsAt).getTime() - new Date(left.startsAt).getTime() || new Date(right.createdAt).getTime() - new Date(left.createdAt).getTime(),
  );

  function search(nextQuery: string, error: string) {
    setQuery(nextQuery);
    void change('search', {
      request: () => loadWorkspaceArchives(workspace.id, nextQuery),
      done: (found) => {
        setData(() => found);
        window.history.pushState({}, '', `/workspace?workspaceId=${workspace.id}${nextQuery ? `&q=${encodeURIComponent(nextQuery)}` : ''}`);
      },
      error,
    });
  }

  function submitSearch(submitEvent: FormEvent<HTMLFormElement>) {
    submitEvent.preventDefault();
    search(normalizedQuery, 'Unable to search archives');
  }

  function reset() {
    search('', 'Unable to reset archive search');
  }

  function seed(eventId: string) {
    void change(eventId, {
      request: () => postJSON<EventDTO>(`/api/events/${eventId}/archive/seed-draft`, {}),
      done: (seeded) => {
        onSeeded(seeded);
        setData((current) => (current ?? []).map((archive) => (archive.eventId === eventId ? { ...archive, seededEventId: seeded.id } : archive)));
        notices.setMessage(`Seeded next draft: ${seeded.title}`);
      },
      error: 'Unable to seed next draft',
    });
  }

  return (
    <>
      <div className="mt-6 space-y-3">
        <div className="flex items-center justify-between gap-3">
          <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Events</p>
          {coordinator ? (
            <a className="btn-primary px-3 text-xs" href={`/events/new?workspaceId=${workspace.id}`}>
              New event
            </a>
          ) : null}
        </div>

        <div className="space-y-3">
          {events.length === 0 ? (
            <div className="rounded-2xl border border-dashed border-stroke-subtle bg-surface-inset p-5 text-sm text-fg-secondary">
              <p className="font-medium text-fg-primary">No events yet</p>
              <p className="mt-1 leading-6">{coordinator ? 'Nothing on the sheet. New event starts a draft.' : 'Shows appear here once an owner or organizer plans them.'}</p>
            </div>
          ) : null}
          {events.map((event) => {
            const archive = archiveByEventId.get(event.id) ?? null;

            return (
            <article key={event.id} className={`border p-4 ${eventStatusSurface(event.status)}`}>
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <h3 className="text-lg font-bold text-fg-primary">{event.title}</h3>
                  <p className="mt-1 text-sm text-fg-secondary">{formatShowTime(event.startsAt, event.timeZone)}</p>
                  <p className="mt-2 text-sm leading-6 text-fg-secondary line-clamp-3">{event.publicDescription}</p>
                </div>
                <span className={`border px-3 py-1 text-xs uppercase tracking-[0.2em] ${eventStatusTone(event.status)}`}>{eventStatusLabel(event.status)}</span>
              </div>
              <p className="mt-3 text-sm font-medium text-fg-primary">{eventStatusSummary(event.status)}</p>
              {event.hiddenReason ? <p className="mt-2 text-sm font-medium text-status-danger">The people who run this site have hidden the public page. The event says why.</p> : null}
              <div className="mt-4 rounded-2xl border border-stroke-subtle bg-surface-inset px-4 py-3 text-sm text-fg-secondary">{eventCountLabel(event)}</div>
              {!isDraftEvent(event.status) ? <p className="mt-3 text-sm leading-6 text-fg-secondary">{staffingStatusCopy(event)}</p> : null}
              <div className="mt-4 flex flex-wrap gap-2 text-sm">
                <a className="btn-primary px-3" href={`/events/${event.id}`}>
                  {!coordinator ? 'Open event' : isDraftEvent(event.status) ? 'Finish draft' : isClosedEvent(event.status) ? 'Open archive' : 'View editor'}
                </a>
                {isDraftEvent(event.status) && canPublishEvents(workspace.role) ? (
                  <a className="btn-secondary px-3" href={`/events/${event.id}`}>
                    Publish checklist
                  </a>
                ) : null}
                {isPublishedEvent(event.status) ? (
                  <>
                    {canWorkDoor(workspace.role) ? (
                      <a className="btn-secondary px-3" href={`/door/${event.id}`}>
                        Open Door
                      </a>
                    ) : null}
                    {event.publicUrl ? (
                      <a className="btn-secondary px-3" href={event.publicUrl}>
                        Share public page
                      </a>
                    ) : null}
                    {canPublishEvents(workspace.role) ? (
                      <a className="btn-secondary px-3" href={`/events/${event.id}`}>
                        End night
                      </a>
                    ) : null}
                  </>
                ) : null}
                {isClosedEvent(event.status) && owner ? (
                  <>
                    <div className="rounded-2xl border border-status-info/20 bg-status-surface-info px-3 py-3 text-sm text-status-info">
                      <p className="text-[11px] uppercase tracking-[0.2em] text-status-info">Archive ready after closeout</p>
                      <p className="mt-2 leading-6">Use the private archive to seed the next draft from the event editor.</p>
                    </div>
                    {archives ? (
                      archive?.seededEventId ? (
                        <a className="btn-primary px-3" href={`/events/${archive.seededEventId}`}>
                          Open seeded draft
                        </a>
                      ) : (
                        <button
                          className="btn-primary px-3"
                          type="button"
                          onClick={() => seed(event.id)}
                          disabled={busy !== null}
                        >
                          {busy === event.id ? 'Seeding…' : 'Seed next draft'}
                        </button>
                      )
                    ) : null}
                  </>
                ) : null}
              </div>
            </article>
            );
          })}
        </div>
      </div>

      {coordinator && !archives && loading ? <PanelLoading title="Workspace archive" /> : null}
      {archives ? (
        <section className="space-y-3 rounded-panel border border-stroke-subtle bg-surface-panel p-6">
          <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Workspace archive</p>
          <div className="rounded-2xl border border-status-info/20 bg-status-surface-info p-4 text-sm leading-6 text-status-info">
            <p className="text-[11px] uppercase tracking-[0.2em] text-status-info">Notes from past events</p>
            <p className="mt-2">{normalizedQuery ? 'Showing search results only. Reset to see every archive.' : archiveLearningLoopCopy(orderedArchives)}</p>
          </div>

          <form className="flex flex-wrap items-end gap-3 rounded-2xl border border-stroke-subtle bg-surface-inset p-4" onSubmit={submitSearch}>
            <label className="min-w-0 flex-[1_1_16rem] space-y-2 text-sm">
              <span className="text-fg-secondary">Search archives</span>
              <input
                className="field py-3"
                placeholder="Search titles, locations, or notes"
                value={query}
                onChange={(event) => setQuery(event.target.value)}
              />
            </label>
            <button className="btn-primary px-4" type="submit" disabled={busy !== null}>
              {busy === 'search' ? 'Searching…' : 'Search'}
            </button>
            <button
              className="btn-secondary px-4"
              type="button"
              onClick={reset}
              disabled={busy !== null}
            >
              Reset
            </button>
          </form>

          <div className="space-y-3">
            {orderedArchives.length === 0 ? (
              <div className="rounded-2xl border border-dashed border-stroke-subtle bg-surface-inset p-5 text-sm text-fg-secondary">
                <p className="font-medium text-fg-primary">{normalizedQuery ? 'No archives matched your search' : 'No archives yet'}</p>
                <p className="mt-1 leading-6">
                  {normalizedQuery ? 'Try a different search or reset the filter to show every private archive.' : 'Close an event to add its summary here.'}
                </p>
              </div>
            ) : null}

            {orderedArchives.map((archive) => (
              <article key={archive.id} className="border border-stroke-subtle bg-surface-inset p-4">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div>
                    <h3 className="text-lg font-bold text-fg-primary">{archive.title}</h3>
                    <p className="mt-1 text-sm text-fg-secondary">Starts {formatShowTime(archive.startsAt, archive.timeZone)}</p>
                    <p className="mt-1 text-sm text-fg-secondary">Location {archive.locationDisplay}</p>
                  </div>
                  <span className="border border-stroke-subtle bg-surface-inset px-3 py-1 text-xs uppercase tracking-[0.2em] text-fg-secondary">
                    {archive.noteCount === 1 ? '1 note' : `${archive.noteCount} notes`}
                  </span>
                </div>

                <p className="mt-3 text-sm font-medium text-fg-primary">{archive.seededEventId ? 'Seeded draft ready' : 'No seeded draft yet'}</p>

                <div className="mt-4 flex flex-wrap gap-2 text-sm">
                  <a className="btn-primary px-3" href={`/events/${archive.eventId}`}>
                    Open archive
                  </a>
                  {owner ? (
                    archive.seededEventId ? (
                      <a className="btn-secondary px-3" href={`/events/${archive.seededEventId}`}>
                        Open seeded draft
                      </a>
                    ) : (
                      <button
                        className="btn-primary px-3"
                        type="button"
                        onClick={() => seed(archive.eventId)}
                        disabled={busy !== null}
                      >
                        {busy === archive.eventId ? 'Seeding…' : 'Seed next draft'}
                      </button>
                    )
                  ) : null}
                </div>
              </article>
            ))}
          </div>
        </section>
      ) : null}
    </>
  );
}
