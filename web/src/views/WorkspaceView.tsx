import { useEffect, useMemo, useState } from 'react';
import { Brand } from '../ui/Brand';
import { api, postJSON } from '../api';
import { ATProtoIdentityPanel } from '../components/ATProtoIdentityPanel';
import { BlockedWorkspaceNotice } from '../components/BlockedWorkspaceNotice';
import { CreateWorkspaceForm, NewWorkspace } from '../components/CreateWorkspaceForm';
import { DevEmailOutbox } from '../components/DevEmailOutbox';
import { WorkspaceCommitmentsPanel } from '../components/WorkspaceCommitmentsPanel';
import { WorkspaceContactsPanel } from '../components/WorkspaceContactsPanel';
import { WorkspaceEventsPanel } from '../components/WorkspaceEventsPanel';
import { WorkspaceInvitationsPanel } from '../components/WorkspaceInvitationsPanel';
import { WorkspaceInviteForm } from '../components/WorkspaceInviteForm';
import { WorkspaceRemindersPanel } from '../components/WorkspaceRemindersPanel';
import { PaymentAccountPanel } from '../components/PaymentAccountPanel';
import { WorkspaceSwitcher } from '../components/WorkspaceSwitcher';
import { WorkspaceTemplatesPanel } from '../components/WorkspaceTemplatesPanel';
import { ParticipantWorkspaceHome } from '../components/ParticipantWorkspaceHome';
import { PendingInvitations } from '../components/PendingInvitations';
import { MembershipAccess } from '../components/MembershipAccess';
import { SignInBar } from '../components/SignInBar';
import { usePageTitle } from '../pageTitle';
import { ActionNotice } from '../ui/ActionNotice';
import { canPlanEvents, canPublishEvents, canWorkDoor, roleLabel } from '../modules/workspace/memberAuthority';
import { isClosedEvent, isDraftEvent, isPublishedEvent } from '../modules/eventLifecycle/eventLifecycle';
import { formatShowTime, showPhase } from '../modules/showTime/showTime';
import { getRequestedWorkspaceId } from '../modules/workspace/workspaceModel';
import { loadWorkspaceEvents, selectWorkspace } from '../modules/workspace/workspaceLoaders';
import type { CurrentUserDTO, CurrentWorkspaceDTO, EventDTO, EventStatus, WorkspaceDTO, WorkspaceRole } from '../domain';

function signOut() {
  void postJSON('/api/auth/logout', {}).finally(() => {
    window.location.href = '/login';
  });
}

type OperatorAction = {
  label: string;
  href: string;
  variant: 'primary' | 'secondary' | 'ghost';
};

type OperatorGuidance = {
  eyebrow: string;
  title: string;
  body: string;
  tone: 'amber' | 'emerald' | 'fuchsia' | 'zinc';
  actions: OperatorAction[];
};

/** The one closest to now, which is the one to work on. */
function nearest(events: EventDTO[], now: number) {
  const distance = (event: EventDTO) => Math.abs(Date.parse(event.startsAt) - now);
  return events.reduce<EventDTO | null>((best, event) => (best && distance(best) <= distance(event) ? best : event), null);
}

function showActions(event: EventDTO, role: WorkspaceRole | undefined): OperatorAction[] {
  return [
    canWorkDoor(role) ? { label: 'Open Door', href: `/door/${event.id}`, variant: 'primary' } : { label: 'Open event', href: `/events/${event.id}`, variant: 'primary' },
    ...(event.publicUrl ? [{ label: 'Share public page', href: event.publicUrl, variant: 'secondary' as const }] : []),
  ];
}

export function buildOperatorGuidance(events: EventDTO[], workspaceId: string, role: WorkspaceRole | undefined, now = Date.now()): OperatorGuidance {
  const planner = canPlanEvents(role);
  const draft = planner ? nearest(events.filter((event) => isDraftEvent(event.status)), now) : null;
  const published = events.filter((event) => isPublishedEvent(event.status));
  const inPhase = (phase: ReturnType<typeof showPhase>) => nearest(published.filter((event) => showPhase(event, now) === phase), now);
  const onNow = inPhase('on');
  // Closing a show that is over is up to an owner. Nobody else has anything to do for it.
  const over = canPublishEvents(role) ? inPhase('over') : null;
  const next = inPhase('before');
  // Only owners and finance can read a report.
  const newestClosed = role === 'owner' || role === 'finance' ? events.find((event) => isClosedEvent(event.status)) ?? null : null;

  if (events.length === 0 && planner) {
    return {
      eyebrow: 'Start here',
      title: 'Create the first event',
      body: 'Nothing on the sheet yet. Draft an event, then publish its page once the details hold.',
      tone: 'amber',
      actions: [
        { label: 'Create event', href: `/events/new?workspaceId=${workspaceId}`, variant: 'primary' },
        { label: 'Import occurrences', href: `/workspace/${workspaceId}/cultural-imports`, variant: 'ghost' },
        { label: 'Lifecycle worklist', href: `/workspace/${workspaceId}/lifecycle-intents`, variant: 'ghost' },
        ...(role === 'owner' ? [{ label: 'Invite member', href: '#invite-member', variant: 'secondary' } as OperatorAction] : []),
      ],
    };
  }

  if (onNow) {
    return {
      eyebrow: 'On now',
      title: onNow.title,
      body: canPublishEvents(role) ? 'Check guests in at the Door. Run End of Night once the room has cleared.'
        : canWorkDoor(role) ? 'Check guests in at the Door.' : 'Open the event for its times and shifts.',
      tone: 'emerald',
      actions: [...showActions(onNow, role), ...(canPublishEvents(role) ? [{ label: 'End night', href: `/events/${onNow.id}`, variant: 'ghost' as const }] : [])],
    };
  }

  if (over) {
    return {
      eyebrow: 'Wrap up',
      title: `Close ${over.title}`,
      body: 'The show is over. Run End of Night to close it and get the report.',
      tone: 'emerald',
      actions: [{ label: 'End night', href: `/events/${over.id}`, variant: 'primary' }],
    };
  }

  if (draft) {
    return {
      eyebrow: 'In draft',
      title: `Finish ${draft.title}`,
      body: 'Not public yet. Work through the publish checklist, then put the page up.',
      tone: 'amber',
      actions: [
        { label: 'Continue editing', href: `/events/${draft.id}`, variant: 'primary' },
        { label: 'Create next event', href: `/events/new?workspaceId=${workspaceId}`, variant: 'secondary' },
      ],
    };
  }

  if (next) {
    return {
      eyebrow: 'Next show',
      title: next.title,
      body: `Starts ${formatShowTime(next.startsAt, next.timeZone)}. ${canWorkDoor(role) ? 'Check guests in at the Door when they arrive.' : 'Open the event for its times and shifts.'}`,
      tone: 'emerald',
      actions: showActions(next, role),
    };
  }

  if (newestClosed) {
    return {
      eyebrow: 'Wrapped',
      title: `Review ${newestClosed.title}`,
      body: planner ? 'The report is in. Read it before you draft the next one.' : 'The report and the settlement are in.',
      tone: 'fuchsia',
      actions: [
        { label: 'View report', href: `/events/${newestClosed.id}`, variant: 'primary' },
        ...(planner ? [{ label: 'Create next event', href: `/events/new?workspaceId=${workspaceId}`, variant: 'secondary' as const }] : []),
      ],
    };
  }

  if (!planner) {
    return {
      eyebrow: 'Ready',
      title: 'No show is coming up',
      body: 'A show appears here once an owner publishes it.',
      tone: 'zinc',
      actions: [{ label: 'My assignments', href: '/participant', variant: 'primary' }],
    };
  }

  return {
    eyebrow: 'Ready',
    title: 'Ready for the next one',
    body: 'No draft and no show coming up. Start the next event from here.',
    tone: 'zinc',
    actions: [{ label: 'Create event', href: `/events/new?workspaceId=${workspaceId}`, variant: 'primary' }],
  };
}

function toneSurface(tone: OperatorGuidance['tone']) {
  switch (tone) {
    case 'amber':
      return 'border-status-warning/20 bg-status-surface-warning';
    case 'emerald':
      return 'border-status-success/20 bg-status-surface-success';
    case 'fuchsia':
      return 'border-status-info/20 bg-status-surface-info';
    case 'zinc':
      return 'border-stroke-subtle bg-surface-inset';
  }
}

function toneLabel(tone: OperatorGuidance['tone']) {
  switch (tone) {
    case 'amber':
      return 'text-status-warning';
    case 'emerald':
      return 'text-status-success';
    case 'fuchsia':
      return 'text-status-info';
    case 'zinc':
      return 'text-fg-primary';
  }
}

export function WorkspaceView() {
  const [me, setMe] = useState<CurrentUserDTO | null>(null);
  const [workspace, setWorkspace] = useState<CurrentWorkspaceDTO | null>(null);
  const [events, setEvents] = useState<EventDTO[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [workspaceNotice, setWorkspaceNotice] = useState<string | null>(null);
  // The workspace to show, and what to say once it is there. A new object loads the page again.
  const [opened, setOpened] = useState(() => ({ id: getRequestedWorkspaceId(), notice: null as string | null }));

  const notices = { setError, setMessage: setWorkspaceNotice };
  usePageTitle(workspace?.name);

  const workspaceSummaries = useMemo(() => me?.workspaces ?? [], [me]);
  const orderedEvents = useMemo(() => [...events].sort((left, right) => new Date(right.startsAt).getTime() - new Date(left.startsAt).getTime()), [events]);
  const statusCounts = useMemo(
    () =>
      orderedEvents.reduce(
        (accumulator, event) => {
          accumulator[event.status] += 1;
          return accumulator;
        },
        { draft: 0, published: 0, postponed: 0, cancelled: 0, end_of_night: 0 } satisfies Record<EventStatus, number>,
      ),
    [orderedEvents],
  );
  // Owners and organizers plan events and see the workspace's coordination
  // data; crew, door and finance see the events they work and their own tasks.
  const coordinator = canPlanEvents(workspace?.role);
  const owner = workspace?.role === 'owner';
  const guidance = useMemo(() => buildOperatorGuidance(orderedEvents, workspace?.id ?? '', workspace?.role), [orderedEvents, workspace?.id, workspace?.role]);

  useEffect(() => {
    let cancelled = false;

    async function loadWorkspaceData(nextWorkspace: CurrentWorkspaceDTO) {
      const loadedEvents = await loadWorkspaceEvents(nextWorkspace.id);
      if (!cancelled) {
        setWorkspace(nextWorkspace);
        setEvents(loadedEvents ?? []);
      }
    }

    async function load() {
      setLoading(true);
      setError(null);
      setWorkspaceNotice(null);

      try {
        const user = await api<CurrentUserDTO>('/api/me');
        if (cancelled) return;
        setMe(user);

        if (user.workspaces.length === 0) {
          setWorkspace(null);
          setEvents([]);
          return;
        }

        const fallback = await selectWorkspace(user, opened.id);
        if (cancelled) return;

        if (fallback && fallback.workspace.role === 'participant') {
          // Participants have no operator access: show their landing page only.
          setWorkspace(fallback.workspace);
          setEvents([]);
          setWorkspaceNotice(fallback.notice ?? opened.notice);
        } else if (fallback) {
          await loadWorkspaceData(fallback.workspace);
          if (!cancelled) setWorkspaceNotice(fallback.notice ?? opened.notice);
        } else {
          setWorkspace(null);
          setEvents([]);
        }
      } catch (caught) {
        if (!cancelled) {
          setError(caught instanceof Error ? caught.message : 'Unable to load workspace');
        }
      } finally {
        if (!cancelled) {
          setLoading(false);
        }
      }
    }

    void load();

    return () => {
      cancelled = true;
    };
  }, [opened]);

  function openWorkspace(id: string, notice: string) {
    window.history.pushState({}, '', `/workspace?workspaceId=${id}`);
    setOpened({ id, notice });
  }

  function openCreated(created: WorkspaceDTO) {
    openWorkspace(created.id, `Created ${created.name}. You can invite members or start the first event now.`);
  }

  const workspaceId = workspace?.id ?? '';
  const heading = me?.workspaces.length === 0
    ? { title: 'Workspace', text: 'Join the workspace of a collective, or start your own.' }
    : workspace?.role === 'participant'
      ? { title: 'Workspace', text: 'Your shifts and the places you can still claim.' }
      : { title: 'Operator home', text: 'What is on, who is working it, and what still needs closing out.' };

  return (
    <main className="min-h-screen px-4 py-6 text-fg-primary sm:px-6 lg:px-8">
      <section className="mx-auto w-full max-w-6xl space-y-6">
        <header className="flex flex-col gap-4 rounded-panel border border-stroke-subtle bg-surface-panel p-6 sm:flex-row sm:items-center sm:justify-between">
          <div>
            <Brand />
            <h1 className="mt-4 text-3xl font-bold text-fg-primary">{heading.title}</h1>
            <p className="mt-2 max-w-2xl text-sm leading-6 text-fg-secondary">
              {heading.text}
            </p>
          </div>

          <div className="flex flex-wrap gap-2 text-sm lg:max-w-md lg:justify-end">
			{me ? <a className="btn-secondary px-4 text-sm" href="/participant">
			  My assignments
			</a> : null}
            {!me && !loading ? <a className="btn-secondary px-4 text-sm" href="/login">
              Sign in
            </a> : null}
            <a className="btn-secondary px-4 text-sm" href="/discover">
              Public discovery
            </a>
            <button className="btn-secondary px-4 text-sm" type="button" onClick={signOut}>
              Sign out
            </button>
          </div>
        </header>

        {error && !workspace ? <div role="alert" className="rounded-2xl border border-status-danger/20 bg-status-surface-danger px-4 py-3 text-sm text-status-danger">
          <p>{error}</p>
          {!loading ? <button type="button" className="btn-secondary mt-3 px-4 text-sm" onClick={() => window.location.reload()}>Retry workspace</button> : null}
        </div> : null}
        {me ? <SignInBar /> : null}
        <ActionNotice error={workspace ? error : null} message={workspaceNotice} onDismiss={() => { setError(null); setWorkspaceNotice(null); }} />
        {!loading && workspace?.blockedReason ? <BlockedWorkspaceNotice reason={workspace.blockedReason} /> : null}
        {!loading && me ? (
          <PendingInvitations
            invitations={me.invitations}
            onJoined={(joined) => openWorkspace(joined.id, `You joined ${joined.name}.`)}
            onDeclined={(declined) => setMe({ ...me, invitations: me.invitations.filter((invitation) => invitation.id !== declined.id) })}
            setError={setError}
          />
        ) : null}
        {!loading && me ? <ATProtoIdentityPanel /> : null}

        {loading ? (
          <section className="grid gap-6 lg:grid-cols-[1.15fr_0.85fr]">
            <div className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
              <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Loading workspace</p>
              <h2 className="mt-2 text-3xl font-bold text-fg-primary">Stand by</h2>
              <p className="mt-2 max-w-2xl text-sm leading-6 text-fg-secondary">Checking your access and loading the events.</p>
            </div>

            <aside className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
              <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Workspace access</p>
              <p className="mt-2 text-sm leading-6 text-fg-secondary">You can work in more than one workspace. Switch here.</p>
              <a className="btn-secondary mt-4 inline-flex px-4 text-sm" href="/discover">
                Public discovery
              </a>
              <div className="mt-4 space-y-2">
                <div className="rounded-2xl border border-stroke-subtle bg-surface-inset px-4 py-3 text-sm text-fg-muted">Loading access…</div>
              </div>
            </aside>
          </section>
        ) : me && me.workspaces.length === 0 ? (
          <section className="grid gap-6 lg:grid-cols-[1.2fr_0.8fr]">
            <div className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
              <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">No workspace yet</p>
              <h2 className="mt-2 text-2xl font-bold text-fg-primary">Create one to start</h2>
              <p className="mt-2 text-sm leading-6 text-fg-secondary">A workspace holds the events, the crew and the reports. Nothing can be invited or published without one.</p>
              <p className="mt-2 text-sm leading-6 text-fg-secondary [overflow-wrap:anywhere]">Joining someone else&apos;s? Ask an owner to invite {me.email}. The invitation then shows here.</p>
            </div>

            <div className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
              <CreateWorkspaceForm onCreated={openCreated} setError={setError} />
            </div>
          </section>
        ) : workspace && workspace.role === 'participant' ? (
          <ParticipantWorkspaceHome workspace={workspace} workspaces={workspaceSummaries} email={me?.email}>
            <NewWorkspace onCreated={openCreated} setError={setError} />
          </ParticipantWorkspaceHome>
        ) : workspace ? (
          <>
            <section className="grid gap-6 lg:grid-cols-[1.15fr_0.85fr]">
              <div className="min-w-0 space-y-6">
                <div className="grid gap-4 xl:grid-cols-[1.08fr_0.92fr]">
                  <div className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
                    <div className="flex flex-wrap items-start justify-between gap-3">
                      <div>
                        <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Current workspace</p>
                        <h2 className="mt-2 text-3xl font-bold text-fg-primary">{workspace.name}</h2>
                        <p className="mt-2 text-sm text-fg-secondary">You are signed in as {me?.email ?? 'a member'}.</p>
                      </div>
                      <span className="border border-stroke-subtle bg-surface-inset px-3 py-1 text-xs uppercase tracking-[0.2em] text-fg-secondary">{roleLabel(workspace.role)}</span>
                    </div>
                    {coordinator ? (
                      <nav className="mt-4 flex flex-wrap gap-x-4 gap-y-2 text-sm" aria-label="Workspace tools">
                        <a className="text-fg-primary underline underline-offset-4" href={`/workspace/${workspace.id}/announcements`}>Announcements</a>
                        {owner ? <>
                          <a className="text-fg-primary underline underline-offset-4" href={`/workspace/${workspace.id}/lifecycle-intents`}>Open lifecycle worklist</a>
                          <a className="text-fg-primary underline underline-offset-4" href={`/workspace/${workspace.id}/venue-access`}>Venue access worksheets</a>
                          <a className="text-fg-primary underline underline-offset-4" href={`/workspace/${workspace.id}/members`}>Manage members</a>
                        </> : null}
                      </nav>
                    ) : null}

                    <div className="mt-6 grid grid-cols-[repeat(auto-fit,minmax(min(7.5rem,100%),1fr))] gap-2 sm:gap-3">
                      {coordinator ? (
                      <div className="min-w-0 border border-stroke-subtle bg-surface-inset p-3 sm:p-4">
                        <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Members</p>
                        <p className="mt-2 text-2xl font-semibold text-fg-primary">{workspace.members.length}</p>
                      </div>
                      ) : null}
                      {coordinator ? (
                      <div className="min-w-0 border border-stroke-subtle bg-surface-inset p-3 sm:p-4">
                        <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Invites</p>
                        <p className="mt-2 text-2xl font-semibold text-fg-primary">{workspace.invitations.length}</p>
                      </div>
                      ) : null}
                      <div className="min-w-0 border border-stroke-subtle bg-surface-inset p-3 sm:p-4">
                        <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Events</p>
                        <p className="mt-2 text-2xl font-semibold text-fg-primary">{events.length}</p>
                      </div>
                    </div>

                    <div className="mt-6 grid grid-cols-[repeat(auto-fit,minmax(min(7.5rem,100%),1fr))] gap-2 sm:gap-3">
                      <div className="min-w-0 border border-stroke-subtle bg-surface-inset p-3 sm:p-4">
                        <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Draft</p>
                        <p className="mt-2 text-2xl font-semibold text-fg-primary">{statusCounts.draft}</p>
                      </div>
                      <div className="min-w-0 border border-stroke-subtle bg-surface-inset p-3 sm:p-4">
                        <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Live</p>
                        <p className="mt-2 text-2xl font-semibold text-fg-primary">{statusCounts.published}</p>
                      </div>
                      {statusCounts.postponed ? (
                        <div className="min-w-0 border border-stroke-subtle bg-surface-inset p-3 sm:p-4">
                          <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Postponed</p>
                          <p className="mt-2 text-2xl font-semibold text-fg-primary">{statusCounts.postponed}</p>
                        </div>
                      ) : null}
                      {statusCounts.cancelled ? (
                        <div className="min-w-0 border border-stroke-subtle bg-surface-inset p-3 sm:p-4">
                          <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Cancelled</p>
                          <p className="mt-2 text-2xl font-semibold text-fg-primary">{statusCounts.cancelled}</p>
                        </div>
                      ) : null}
                      <div className="min-w-0 border border-stroke-subtle bg-surface-inset p-3 sm:p-4">
                        <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Closed</p>
                        <p className="mt-2 text-2xl font-semibold text-fg-primary">{statusCounts.end_of_night}</p>
                      </div>
                    </div>
                  </div>

                  <div className={`rounded-panel border p-6 ${toneSurface(guidance.tone)}`}>
                    <p className={`text-xs uppercase tracking-[0.2em] ${toneLabel(guidance.tone)}`}>{guidance.eyebrow}</p>
                    <h3 className="mt-2 text-2xl font-semibold text-fg-primary">{guidance.title}</h3>
                    <p className="mt-3 max-w-xl text-sm leading-6 text-fg-secondary">{guidance.body}</p>
                    <div className="mt-6 flex flex-wrap gap-2 text-sm">
                      {guidance.actions.map((action) =>
                        action.variant === 'primary' ? (
                          <a key={action.label} className="btn-primary px-4 text-sm" href={action.href}>
                            {action.label}
                          </a>
                        ) : action.variant === 'secondary' ? (
                          <a key={action.label} className="btn-secondary px-4 text-sm" href={action.href}>
                            {action.label}
                          </a>
                        ) : (
                          <a key={action.label} className="btn-ghost px-4 text-sm" href={action.href}>
                            {action.label}
                          </a>
                        ),
                      )}
                    </div>
                  </div>
                </div>

                {coordinator ? (
                <div className="mt-6 space-y-3">
                  <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Members</p>
                  <div className="space-y-2">
                    {workspace.members.length === 0 ? (
                      <div className="rounded-2xl border border-dashed border-stroke-subtle bg-surface-inset p-5 text-sm text-fg-secondary">
                        <p className="font-medium text-fg-primary">No members yet</p>
                        <p className="mt-1 leading-6">People you invite appear here once they accept.</p>
                      </div>
                    ) : null}
                    {workspace.members.map((member) => (
                      <div key={member.id} className="grid grid-cols-[repeat(auto-fit,minmax(min(14rem,100%),1fr))] gap-3 rounded-2xl border border-stroke-subtle bg-surface-inset px-4 py-3 text-sm">
                        <div>
                          <p className="font-bold text-fg-primary">{member.displayName ?? member.email}</p>
                          <p className="text-fg-secondary">{member.email}</p>
                        </div>
                        <div>
                          <span className="border border-stroke-subtle bg-surface-inset px-3 py-1 text-[11px] uppercase tracking-[0.2em] text-fg-secondary">{roleLabel(member.role)}</span>
                          <MembershipAccess member={member} />
                        </div>
                      </div>
                    ))}
                  </div>
                </div>
                ) : null}

                <WorkspaceEventsPanel key={`events:${workspace.id}`} workspace={workspace} events={orderedEvents} onSeeded={(seeded) => setEvents((current) => [...current.filter((event) => event.id !== seeded.id), seeded])} notices={notices} />

                {coordinator ? <WorkspaceTemplatesPanel key={`templates:${workspace.id}`} workspaceId={workspace.id} canManage={owner} notices={notices} /> : null}

                {coordinator ? (
                  <WorkspaceContactsPanel key={`contacts:${workspace.id}`} workspaceId={workspace.id} canManage={owner} notices={notices}>
                    <WorkspaceRemindersPanel key={`reminders:${workspace.id}`} workspaceId={workspace.id} canManage={owner} notices={notices} />
                  </WorkspaceContactsPanel>
                ) : null}

                <WorkspaceCommitmentsPanel key={`commitments:${workspace.id}`} workspaceId={workspace.id} events={orderedEvents} canManage={owner} onlyOwn={!coordinator} notices={notices} />
              </div>

              <aside className="min-w-0 space-y-6">
                <WorkspaceInviteForm
                  key={`invite:${workspace.id}`}
                  workspaceId={workspace.id}
                  role={workspace.role}
                  onInvited={(invitation) => setWorkspace((current) => current ? {
                    ...current,
                    // The server replaces an invitation that was still open for the same address.
                    invitations: [...current.invitations.filter((other) => other.acceptedAt !== null || other.email !== invitation.email), invitation],
                  } : current)}
                  setError={setError}
                />

                {owner || workspace.role === 'finance' ? <PaymentAccountPanel key={`payment-account:${workspace.id}`} workspaceId={workspace.id} canConnect={owner} notices={notices} /> : null}

                {coordinator ? (
                  <WorkspaceInvitationsPanel
                    workspaceId={workspace.id}
                    invitations={workspace.invitations}
                    canCancel={owner}
                    onCancelled={(cancelled) => setWorkspace((current) => current ? { ...current, invitations: current.invitations.filter((invitation) => invitation.id !== cancelled.id) } : current)}
                    setError={setError}
                  />
                ) : null}

                <WorkspaceSwitcher workspaces={workspaceSummaries} currentId={workspace.id}>
                  <NewWorkspace onCreated={openCreated} setError={setError} />
                </WorkspaceSwitcher>

                <DevEmailOutbox key={`outbox:${workspace.id}`} refresh={workspace.invitations.length} />
              </aside>
            </section>

            <p className="px-1 text-xs uppercase tracking-[0.2em] text-fg-muted">Workspace ID {workspaceId}</p>
          </>
        ) : null}
      </section>
    </main>
  );
}
