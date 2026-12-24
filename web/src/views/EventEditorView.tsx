import { TechSheetsPanel } from '../components/TechSheetsPanel';
import { MoneyField } from '../components/MoneyField';
import { AvailabilityPollsPanel } from '../components/AvailabilityPollsPanel';
import type { PollOption } from '../modules/availabilityPolls/model';
import { useCallback, useEffect, useMemo, useState } from 'react';
import type { FormEvent } from 'react';
import { api, patchJSON, postJSON } from '../api';
import { eventLifecycleLabel as statusLabel, isCancelledEvent, isClosedEvent, isDraftEvent, isPostponedEvent, isPublishedEvent } from '../modules/eventLifecycle/eventLifecycle';
import {
	buildPayload,
	buildStaffingMemberOptions,
	emptyForm,
	chooseStart,
	chooseTimeZone,
	formFromEvent,
	movesStart,
	formsMatch,
	getWorkspaceId,
	isNewEvent,
	pricingSummary,
	ticketPriceError,
	type FormState,
} from '../modules/eventEditor/eventEditorModel';
import {
	loadEventEditorEvent,
	loadEventEditorRoles,
	loadEventEditorWorkspace,
} from '../modules/eventEditor/eventEditorLoaders';
import { canDownloadSettlementExport } from '../modules/eventEditor/settlementExport';
import { plainWords } from '../modules/plainWords';
import { ActionNotice } from '../ui/ActionNotice';
import { CancelShowPanel, PostponeShowPanel } from '../components/CancelShowPanel';
import { CloseEventButton } from '../components/CloseEventButton';
import { MoveShiftsField } from '../components/MoveShiftsField';
import { MoveShowPanel, type ShowMove } from '../components/MoveShowPanel';
import { TimeZoneField } from '../components/TimeZoneField';
import { formatShowTime, showPhase } from '../modules/showTime/showTime';
import { usePageTitle } from '../pageTitle';
import { canPlanEvents, canPublishEvents, canWorkDoor } from '../modules/workspace/memberAuthority';
import { EventArchivePanel } from '../components/EventArchivePanel';
import { EventCommitmentsPanel } from '../components/EventCommitmentsPanel';
import { EventEmailPanel } from '../components/EventEmailPanel';
import { EventFinanceLinesPanel } from '../components/EventFinanceLinesPanel';
import { EventPicturePanel } from '../components/EventPicturePanel';
import { EventReportPanel } from '../components/EventReportPanel';
import { EventRoleSetupPanel } from '../components/EventRoleSetupPanel';
import { EventTemplatesPanel } from '../components/EventTemplatesPanel';
import { NotificationActivityPanel, ReminderActivityPanel } from '../components/ActivityPanels';
import { FreeTicketsPanel } from '../components/FreeTicketsPanel';
import { PaidTicketsPanel } from '../components/PaidTicketsPanel';
import { PaymentProblemsPanel } from '../components/PaymentProblemsPanel';
import { ParticipantRosterPanel } from '../components/ParticipantRosterPanel';
import { RoleApplicationsPanel } from '../components/RoleApplicationsPanel';
import { SettlementPanel } from '../components/SettlementPanel';
import { StaffingBoardPanel } from '../components/StaffingBoardPanel';
import type {
  CurrentWorkspaceDTO,
  EventDTO,
  EventParticipantDTO,
  EventReportDTO,
  EventRoleDTO,
} from '../domain';

function statusTone(status: EventDTO['status']) {
  switch (status) {
    case 'draft':
      return 'border-status-warning/20 bg-status-surface-warning text-status-warning';
    case 'published':
      return 'border-status-success/20 bg-status-surface-success text-status-success';
    case 'postponed':
      return 'border-status-warning/20 bg-status-surface-warning text-status-warning';
    case 'cancelled':
      return 'border-status-danger/20 bg-status-surface-danger text-status-danger';
    case 'end_of_night':
      return 'border-status-info/20 bg-status-surface-info text-status-info';
  }
}

function statusSummary(event: EventDTO) {
  switch (event.status) {
    case 'draft':
      return 'Private until an owner publishes it.';
    case 'published':
      return showPhase(event) === 'over' ? 'The show is over. The public page says so, and tickets are no longer on sale.' : 'Live. The public page is up.';
    case 'postponed':
      return 'Postponed. The public page says so, and nobody can buy a ticket or check in until the show has a new date.';
    case 'cancelled':
      return 'Cancelled. The public page says so, and nobody can buy a ticket or check in.';
    case 'end_of_night':
      return `${event.cancelledAt ? 'Cancelled, then closed out' : 'Closed out'}. The report is on this page.`;
  }
}


export function EventEditorView({ eventId }: { eventId: string }) {
  const creating = isNewEvent(eventId);
  const workspaceId = useMemo(getWorkspaceId, []);
  const [event, setEvent] = useState<EventDTO | null>(null);
  const [form, setForm] = useState<FormState>(emptyForm);
  const [initialForm, setInitialForm] = useState<FormState>(emptyForm);
  const [loading, setLoading] = useState(!creating);
  const [saving, setSaving] = useState(false);
  const [actioning, setActioning] = useState(false);
  const [message, setMessage] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [currentWorkspace, setCurrentWorkspace] = useState<CurrentWorkspaceDTO | null>(null);
  const [roles, setRoles] = useState<EventRoleDTO[] | null>(null);
  const [participants, setParticipants] = useState<EventParticipantDTO[]>([]);
  // A review or a staffing change can queue a notification, and a review can
  // change the roster. Counting up loads that panel again.
  const [rosterVersion, setRosterVersion] = useState(0);
  const [notificationsVersion, setNotificationsVersion] = useState(0);
  const [reportError, setReportError] = useState<string | null>(null);
  const [reportVersion, setReportVersion] = useState(0);
  const [workspaceError, setWorkspaceError] = useState<string | null>(null);
  const [workspaceRefreshTick, setWorkspaceRefreshTick] = useState(0);
  const [reportAccessDenied, setReportAccessDenied] = useState(false);
  const [settlementAccessDenied, setSettlementAccessDenied] = useState(false);

  const notices = { setError, setMessage };
  const hasWorkspace = workspaceId !== '';
  const closed = isClosedEvent(event?.status);
  const postponed = isPostponedEvent(event?.status);
  const startLocked = event !== null && (postponed || (isPublishedEvent(event.status) && event.reservedCount > 0));
  const savedZone = event?.timeZone;
  const zoneLocked = Boolean(savedZone) && !isDraftEvent(event?.status ?? 'draft');
  const chooseZone = useCallback((timeZone: string) => setForm((current) => chooseTimeZone(current, timeZone, savedZone)), [savedZone]);
  const pricingLocked = (event?.reservedCount ?? 0) > 0 || closed;
  const financeWorkspaceID = event?.workspaceId ?? (creating ? workspaceId : undefined);
  const canManageFinance = canDownloadSettlementExport(currentWorkspace?.id, financeWorkspaceID, currentWorkspace?.role);
  const canEditPricing = canManageFinance;
  const canSelectFreePricing = creating || canEditPricing;
  const financeAccessDenied = reportAccessDenied || settlementAccessDenied;
  // Unknown until the workspace has loaded, so a page that waits for it offers less.
  const role = currentWorkspace?.id === event?.workspaceId ? currentWorkspace?.role : undefined;
  const canManageArchive = closed && currentWorkspace?.role === 'owner' && currentWorkspace?.id === event?.workspaceId;
  const canReviewApplications = currentWorkspace?.role === 'owner' && currentWorkspace?.id === event?.workspaceId;
  // Owners and organizers edit event details; finance may change pricing only.
  // Crew and door see the event read-only.
  const canEditEventDetails = !currentWorkspace || currentWorkspace.role === 'owner' || currentWorkspace.role === 'organizer' || canManageFinance;
  const canViewActivity = currentWorkspace?.id === event?.workspaceId && (currentWorkspace?.role === 'owner' || currentWorkspace?.role === 'organizer');
  const canManageStaffing = currentWorkspace?.role === 'owner' && currentWorkspace?.id === event?.workspaceId && !closed;
  const staffingAssigneeOptions = useMemo(
    () => ({
      members: buildStaffingMemberOptions(currentWorkspace?.members ?? []),
      participants: participants.map((participant) => ({
        value: `participant:${participant.applicationId}`,
        label: `${participant.applicantName} • ${participant.roleName} • ${plainWords(participant.status)}`,
      })),
    }),
    [currentWorkspace?.members, participants],
  );
  const dirty = useMemo(() => !formsMatch(form, initialForm), [form, initialForm]);
  usePageTitle(event?.title);

  useEffect(() => {
    let cancelled = false;

    async function load() {
      if (creating) {
        setLoading(false);
        return;
      }

      setLoading(true);
      setError(null);
      setReportError(null);

      try {
        const loadedEvent = await loadEventEditorEvent(api, eventId);
        if (cancelled) return;

        setEvent(loadedEvent);

        const loadedForm = formFromEvent(loadedEvent);
        setForm(loadedForm);
        setInitialForm(loadedForm);
      } catch (caught) {
        if (!cancelled) {
          setError(caught instanceof Error ? caught.message : 'Unable to load event');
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
  }, [creating, eventId]);

  useEffect(() => {
    if (creating) {
      const blank = emptyForm();
      setEvent(null);
      setForm(blank);
      setInitialForm(blank);
    }
  }, [creating]);

  useEffect(() => {
    let cancelled = false;

    async function loadEventWorkspace() {
      setCurrentWorkspace(null);
      setWorkspaceError(null);
      const requestedWorkspaceID = event?.workspaceId ?? (creating ? workspaceId : '');
      if (!requestedWorkspaceID) {
        return;
      }

      try {
        const loaded = await loadEventEditorWorkspace(api, requestedWorkspaceID);
        if (!cancelled) setCurrentWorkspace(loaded);
      } catch (caught) {
        if (!cancelled) setWorkspaceError(caught instanceof Error ? caught.message : 'Unable to load workspace authority');
      }
    }

    void loadEventWorkspace();

    return () => {
      cancelled = true;
    };
  }, [creating, event?.workspaceId, workspaceId, workspaceRefreshTick]);

  useEffect(() => {
    let cancelled = false;
    setRoles(null);
    if (!event) return;

    void loadEventEditorRoles(api, event.id).then((loaded) => {
      if (!cancelled) setRoles(loaded);
    }).catch((caught) => {
      if (!cancelled) setError(caught instanceof Error ? caught.message : 'Unable to load roles');
    });

    return () => { cancelled = true; };
  }, [event?.id]);

  async function persist() {
    const payload = buildPayload(form);

    if (creating) {
      if (!hasWorkspace) {
        throw new Error('workspaceId is required to create an event');
      }

      const created = await postJSON<EventDTO>(`/api/workspaces/${workspaceId}/events`, payload);
      window.location.href = `/events/${created.id}`;
      return;
    }

    if (!dirty) {
      setMessage('Nothing to save yet');
      return;
    }

    const updated = await patchJSON<EventDTO>(`/api/events/${eventId}`, payload);
    const updatedForm = formFromEvent(updated);
    setEvent(updated);
    setForm(updatedForm);
    setInitialForm(updatedForm);
    setMessage('Saved');
  }

  async function handleChoosePollOption(option: PollOption, moveShifts: boolean) {
    if (dirty || saving || actioning || !event || !isDraftEvent(event.status)) throw new Error('Save event changes before choosing a poll option. An owner can move a published show to another time.');
    setActioning(true); setError(null); setMessage(null);
    try {
      const updated = await patchJSON<EventDTO>(`/api/events/${event.id}`, { pollOptionId: option.id, moveShifts });
      const updatedForm = formFromEvent(updated);
      setEvent(updated); setForm(updatedForm); setInitialForm(updatedForm); setMessage('Poll option applied. Event times saved and poll closed.');
    } finally { setActioning(false); }
  }

  async function handleSubmit(formEvent: FormEvent<HTMLFormElement>) {
    formEvent.preventDefault();
    if (saving || actioning) return;
    setSaving(true);
    setMessage(null);
    setError(null);

    try {
      await persist();
    } catch (caught) {
      if (caught instanceof Error && caught.message === 'no changes provided') {
        setMessage('Nothing changed');
      } else {
        setError(caught instanceof Error ? caught.message : 'Unable to save event');
      }
    } finally {
      setSaving(false);
    }
  }

  async function handlePublish() {
    if (!event || saving || actioning) return;
    if (dirty) {
      setError('Save your changes before publishing.');
      return;
    }
    setActioning(true);
    setMessage(null);
    setError(null);

    try {
      const published = await postJSON<EventDTO>(`/api/events/${event.id}/publish`, {});
      const publishedForm = formFromEvent(published);
      setEvent(published);
      setForm(publishedForm);
      setInitialForm(publishedForm);
      setMessage('Published');
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : 'Unable to publish event');
    } finally {
      setActioning(false);
    }
  }

  async function handleMoveShow(move: ShowMove) {
    if (!event || saving || actioning || dirty) return;
    setActioning(true);
    setMessage(null);
    setError(null);

    try {
      const moved = await postJSON<EventDTO>(`/api/events/${event.id}/move`, move);
      const movedForm = formFromEvent(moved);
      setEvent(moved);
      setForm(movedForm);
      setInitialForm(movedForm);
      setMessage(postponed ? `The show is back on for ${formatShowTime(moved.startsAt, moved.timeZone)}.` : `The show moved to ${formatShowTime(moved.startsAt, moved.timeZone)}.`);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : postponed ? 'Unable to set the new date' : 'Unable to move the show');
    } finally {
      setActioning(false);
    }
  }

  async function takeShowOff(action: 'cancel' | 'postpone') {
    if (!event || saving || actioning) return;
    setActioning(true);
    setMessage(null);
    setError(null);

    try {
      setEvent(await postJSON<EventDTO>(`/api/events/${event.id}/${action}`, {}));
      setMessage(`The show is ${action === 'cancel' ? 'cancelled' : 'postponed'}. Tell your guests.`);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : `Unable to ${action} the show`);
    } finally {
      setActioning(false);
    }
  }

  async function handleEndOfNight() {
    if (!event || saving || actioning) return;
    if (dirty) {
      setError('Save your changes before ending the night.');
      return;
    }
    setActioning(true);
    setMessage(null);
    setError(null);

    try {
      await postJSON<EventReportDTO>(`/api/events/${event.id}/end-of-night`, {});
      setEvent((current) => (current ? { ...current, status: 'end_of_night' } : current));
      setMessage('End of night complete');
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : 'Unable to end event');
    } finally {
      setActioning(false);
    }
  }

  const effective = event ?? null;
  const lifecycleLabel = effective ? statusLabel(effective.status) : creating ? 'Draft' : 'Loading';
  const lifecycleTone = effective ? statusTone(effective.status) : 'border-stroke-subtle bg-surface-inset text-fg-secondary';
  const lifecycleSummary = effective
    ? statusSummary(effective)
    : creating
      ? hasWorkspace
        ? 'Complete the form below to draft the event before publishing.'
        : 'Events are created from a workspace. Open one to start a new event.'
      : 'Loading event details.';

  return (
    <main className="min-h-screen px-4 py-6 text-fg-primary sm:px-6 lg:px-8">
      <section className="mx-auto w-full max-w-6xl space-y-6">
        <header className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
          <div className="flex flex-wrap items-start justify-between gap-4">
            <div>
              <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Event editor</p>
              <h1 className="mt-2 text-3xl font-bold text-fg-primary">{creating ? 'New event' : effective?.title ?? 'Loading event'}</h1>
              <p className="mt-2 text-sm leading-6 text-fg-secondary">Public page, tickets and door for one event.</p>
            </div>

            <div className="flex flex-wrap items-center gap-2 text-sm">
              <span className={`border px-4 py-2 text-xs uppercase tracking-[0.2em] ${lifecycleTone}`}>{lifecycleLabel}</span>
              {effective && currentWorkspace?.id === effective.workspaceId && (currentWorkspace.role === 'owner' || currentWorkspace.role === 'organizer') && <a className="btn-secondary px-4 py-2" href="#availability-polls">Availability polls</a>}
              {effective && currentWorkspace?.id === effective.workspaceId && currentWorkspace.role === 'owner' && <a className="btn-secondary px-4 py-2" href={`/events/${effective.id}/door-links`}>Volunteer door links</a>}
              {effective && currentWorkspace?.id === effective.workspaceId && currentWorkspace.role === 'owner' && <a className="btn-secondary px-4 py-2" href={`/events/${effective.id}/access-info`}>Access worksheet</a>}
              {effective?.publicUrl ? (
                <a className="btn-secondary px-4" href={effective.publicUrl}>
                  Public page
                </a>
              ) : null}
              {effective && canWorkDoor(role) && !effective.cancelledAt && !postponed ? (
                <a className="btn-secondary px-4" href={`/door/${effective.id}`}>
                  Door
                </a>
              ) : null}
              <a className="btn-secondary px-4" href="/workspace">
                Workspace
              </a>
            </div>
          </div>

          {effective?.hiddenReason ? (
            <div className="mt-4 max-w-2xl rounded-2xl border border-status-danger/20 bg-status-surface-danger px-4 py-3 text-sm leading-6 text-status-danger">
              <p className="font-semibold">The people who run this site have hidden the public page.</p>
              <p className="mt-1">Nobody can open it, get a ticket there or apply for a role. Tickets that guests already have stay valid. Publishing or editing the event does not bring the page back.</p>
              <p className="mt-1 whitespace-pre-wrap [overflow-wrap:anywhere]">Reason: {effective.hiddenReason}</p>
            </div>
          ) : (
            <p className="mt-4 max-w-2xl text-sm leading-6 text-fg-secondary">{lifecycleSummary}</p>
          )}

          {effective ? (
            <div className="mt-6 grid gap-3 sm:grid-cols-2 xl:grid-cols-5">
              <div className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
                <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Lifecycle</p>
                <p className="mt-2 text-sm font-medium text-fg-primary">{lifecycleLabel}</p>
              </div>
              <div className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
                <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Public URL</p>
                {effective.hiddenReason ? (
                  <p className="mt-2 text-sm font-medium text-fg-primary">Hidden</p>
                ) : effective.publicUrl ? (
                  <a className="mt-2 block break-all text-sm text-fg-primary underline underline-offset-4" href={effective.publicUrl}>
                    {effective.publicUrl}
                  </a>
                ) : (
                  <p className="mt-2 text-sm font-medium text-fg-primary">Not published yet</p>
                )}
              </div>
              {canWorkDoor(role) ? (
                <div className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
                  <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Door URL</p>
                  <a className="mt-2 block break-all text-sm text-fg-primary underline underline-offset-4" href={`/door/${effective.id}`}>
                    /door/{effective.id}
                  </a>
                </div>
              ) : null}
              <div className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
                <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Reserved / checked in</p>
                <p className="mt-2 text-sm font-medium text-fg-primary">
                  {effective.reservedCount} / {effective.checkedInCount}
                </p>
              </div>
              <div className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4">
                <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Pricing</p>
                <p className="mt-2 text-sm font-medium text-fg-primary">{pricingSummary(effective)}</p>
              </div>
            </div>
          ) : null}
        </header>

        {loading ? <div className="rounded-panel border border-stroke-subtle bg-surface-inset p-6 text-sm text-fg-secondary">Loading event…</div> : null}
        <ActionNotice error={error} message={message} onDismiss={() => { setError(null); setMessage(null); }} />
        {workspaceError ? <div role="alert" className="rounded-2xl border border-status-danger/20 bg-status-surface-danger px-4 py-3 text-sm text-status-danger">
          <p>Workspace access could not be loaded: {workspaceError}</p>
          <button type="button" className="btn-secondary mt-3 px-4 text-sm" onClick={() => setWorkspaceRefreshTick((value) => value + 1)}>Retry workspace access</button>
        </div> : null}
        {reportError ? <div role="alert" className="rounded-2xl border border-status-danger/20 bg-status-surface-danger px-4 py-3 text-sm text-status-danger">
          <p>Report could not be loaded: {reportError}</p>
          <button type="button" className="btn-secondary mt-3 px-4 text-sm" onClick={() => { setReportError(null); setReportVersion((value) => value + 1); }}>Retry report</button>
        </div> : null}
        {financeAccessDenied ? <div role="alert" className="rounded-2xl border border-status-warning/20 bg-status-surface-warning px-4 py-3 text-sm text-status-warning">
          Financial closeout details require an owner or finance workspace role.
        </div> : null}

        {!loading ? (
          <>
            <div className="grid items-start gap-6 lg:grid-cols-[1.15fr_0.85fr]">
            {creating && !hasWorkspace ? (
              <section className="space-y-4 rounded-panel border border-stroke-subtle bg-surface-panel p-6">
                <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Create from workspace</p>
                <h2 className="text-2xl font-bold text-fg-primary">Events start inside a workspace</h2>
                <p className="max-w-xl text-sm leading-6 text-fg-secondary">
                  Open the workspace first, then use its New event button. Every event belongs to a workspace.
                </p>
                <div className="flex flex-wrap gap-3 text-sm">
                  <a className="btn-primary px-4" href="/workspace">
                    Go to workspace
                  </a>
                  <a className="btn-secondary px-4" href="/">
                    Home
                  </a>
                </div>
              </section>
            ) : (
              <form className="space-y-4 rounded-panel border border-stroke-subtle bg-surface-panel p-6" onSubmit={handleSubmit}>
                <fieldset className="min-w-0 space-y-4 border-0 p-0" disabled={saving || actioning || !canEditEventDetails}>
                <legend className="sr-only">Event details</legend>
                <label className="block space-y-2 text-sm">
                  <span className="text-fg-secondary">Title</span>
                  <input
                    className="field py-3"
                    value={form.title}
                    onChange={(event) => setForm((current) => ({ ...current, title: event.target.value }))}
                    required
                    disabled={closed}
                  />
                </label>

                <label className="block space-y-2 text-sm">
                  <span className="text-fg-secondary">Starts at</span>
                  <input
                    className="field py-3"
                    type="datetime-local"
                    value={form.startsAt}
                    onChange={({ target }) => setForm((current) => (event && !isDraftEvent(event.status) ? { ...current, startsAt: target.value } : chooseStart(current, target.value)))}
                    required
                    disabled={closed || startLocked}
                  />
                </label>
                {movesStart(form) ? <MoveShiftsField checked={form.moveShifts} disabled={closed} onChange={(moveShifts) => setForm((current) => ({ ...current, moveShifts }))} /> : null}
                {startLocked ? <p className="text-sm leading-6 text-fg-secondary">{postponed ? 'The show is postponed. An owner can set its new date on this page.' : 'Guests have tickets for this time. An owner can move the show to another time on this page.'}</p> : null}

                <label className="block space-y-2 text-sm">
                  <span className="text-fg-secondary">Ends at (optional)</span>
                  <input className="field py-3" type="datetime-local" value={form.endsAt ?? ''} onChange={(e) => setForm((v) => ({ ...v, endsAt: e.target.value }))} disabled={closed || !isDraftEvent(event?.status ?? 'draft')} />
                </label>

                <TimeZoneField value={form.timeZone} optional={event !== null && !savedZone} disabled={closed || zoneLocked} onChange={chooseZone} />
                <p className="text-sm leading-6 text-fg-secondary">{zoneLocked ? 'An owner can change the time zone by moving the show on this page.' : event && !savedZone ? 'Guests see this show in their own time zone until you choose the one where it happens. Choosing it does not move the show.' : 'The start and end are in this time zone. Everyone sees them in it.'}</p>

                <label className="block space-y-2 text-sm">
                  <span className="text-fg-secondary">Location</span>
                  <input
                    className="field py-3"
                    value={form.locationDisplay}
                    onChange={(event) => setForm((current) => ({ ...current, locationDisplay: event.target.value }))}
                    required
                    disabled={closed}
                  />
                </label>

                <label className="block space-y-2 text-sm">
                  <span className="text-fg-secondary">Public description</span>
                  <textarea
                    className="field min-h-40 py-3"
                    value={form.publicDescription}
                    onChange={(event) => setForm((current) => ({ ...current, publicDescription: event.target.value }))}
                    required
                    disabled={closed}
                  />
                </label>

                <label className="block space-y-2 text-sm">
                  <span className="text-fg-secondary">Ticket allocation</span>
                  <input
                    className="field py-3"
                    type="number"
                    min="1"
                    step="1"
                    value={form.ticketAllocation}
                    onChange={(event) => setForm((current) => ({ ...current, ticketAllocation: event.target.value }))}
                    required
                    disabled={closed}
                  />
                </label>

                <fieldset className={`border p-4 ${pricingLocked || (!creating && !canEditPricing) ? 'border-stroke-subtle bg-surface-inset opacity-70' : 'border-stroke-subtle bg-surface-inset'}`} disabled={pricingLocked || (!creating && !canEditPricing)}>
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
                        name="pricingMode"
                        value="free"
                        checked={form.pricingMode === 'free'}
                        onChange={() => setForm((current) => ({ ...current, pricingMode: 'free', ticketPriceDollars: '0.00' }))}
                        disabled={closed || pricingLocked || !canSelectFreePricing}
                      />
                      <div className="flex flex-col-reverse items-start gap-2">
                        <div>
                          <p className="text-sm font-semibold">Free reservation</p>
                          <p className="mt-1 text-sm leading-6 text-current/80">Guests reserve without paying.</p>
                        </div>
                        <span className="border border-current/15 px-3 py-1 text-[0.7rem] font-semibold uppercase tracking-[0.2em]">Free</span>
                      </div>
                    </label>

                    <label className={`cursor-pointer rounded-2xl border p-4 transition focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-stroke-focus ${form.pricingMode === 'fixed' ? 'border-action-primary bg-surface-panel text-fg-primary ring-1 ring-action-primary' : 'border-stroke-subtle bg-surface-inset text-fg-secondary hover:border-stroke-strong'}`}>
                      <input
                        className="sr-only"
                        type="radio"
                        name="pricingMode"
                        value="fixed"
                        checked={form.pricingMode === 'fixed'}
                        onChange={() => setForm((current) => ({ ...current, pricingMode: 'fixed' }))}
                        disabled={closed || pricingLocked || !canEditPricing}
                      />
                      <div className="flex flex-col-reverse items-start gap-2">
                        <div>
                          <p className="text-sm font-semibold">Fixed paid ticket</p>
                          <p className="mt-1 text-sm leading-6 text-current/80">Guests pay through Stripe Checkout in USD.</p>
                        </div>
                        <span className="border border-current/15 px-3 py-1 text-[0.7rem] font-semibold uppercase tracking-[0.2em]">Paid</span>
                      </div>
                    </label>
                  </div>

                  {form.pricingMode === 'fixed' ? (
                    <MoneyField
                      className="mt-4"
                      label="Price in USD"
                      value={form.ticketPriceDollars}
                      onChange={(ticketPriceDollars) => setForm((current) => ({ ...current, ticketPriceDollars }))}
                      error={ticketPriceError(form.ticketPriceDollars)}
                      hint="Enter dollars; we convert to cents for checkout. The minimum price is $0.50."
                      disabled={closed || pricingLocked || !canEditPricing}
                    />
                  ) : (
                    <p className="mt-4 text-sm leading-6 text-fg-secondary">Free events never send guests to Stripe.</p>
                  )}

                  {pricingLocked ? <p className="mt-4 text-sm leading-6 text-fg-secondary">Pricing is locked once tickets exist or after the event closes.</p> : null}
                  {!canEditPricing ? <p className="mt-4 text-sm leading-6 text-fg-secondary">Fixed paid pricing requires an owner or finance workspace role. Free events can still be created.</p> : null}
                </fieldset>

                {form.pricingMode === 'fixed' ? (
                  <div className="space-y-3 text-sm">
                    <label className="block space-y-2">
                      <span className="text-fg-secondary">Your refund note (optional)</span>
                      <textarea
                        className="field min-h-24 py-3"
                        value={form.refundNote}
                        onChange={(event) => setForm((current) => ({ ...current, refundNote: event.target.value }))}
                        maxLength={500}
                        aria-describedby="refund-note-help"
                        disabled={closed || !canEditPricing}
                      />
                    </label>
                    <p id="refund-note-help" className="leading-6 text-fg-secondary">
                      Say how guests can reach you, and when else you give refunds. It is added to the refund rules, which are the same for every paid event.
                      A change applies to tickets sold after it.
                    </p>
                    {event?.refundPolicy ? (
                      <div className="rounded-2xl border border-stroke-subtle bg-surface-inset p-4 leading-6">
                        <p className="font-semibold text-fg-primary">What guests read before they pay</p>
                        <p className="mt-1 whitespace-pre-wrap text-fg-secondary [overflow-wrap:anywhere]">{event.refundPolicy}</p>
                      </div>
                    ) : <p className="leading-6 text-fg-secondary">The rules appear here after you save.</p>}
                  </div>
                ) : null}

                {!canEditEventDetails ? (
                  <p className="rounded-2xl border border-stroke-subtle bg-surface-inset px-4 py-3 text-sm text-fg-secondary">Owners and organizers edit event details.</p>
                ) : !closed ? (
                  <button className="btn-primary w-full px-4" type="submit" disabled={saving || actioning || !dirty}>
                    {saving ? 'Saving…' : dirty ? (creating ? 'Create event' : 'Save event') : creating ? 'Fill in details' : 'No changes'}
                  </button>
                ) : (
                  <p className="rounded-2xl border border-stroke-subtle bg-surface-inset px-4 py-3 text-sm text-fg-secondary">This event is closed. Editing is disabled.</p>
                )}
                </fieldset>
              </form>
            )}

            <aside className="min-w-0 space-y-6">
              {creating && hasWorkspace ? (
                <section className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
                  <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Publish checklist</p>
                  <h2 className="mt-2 text-2xl font-bold text-fg-primary">Ready to go live?</h2>
                  <ul className="mt-4 space-y-3 text-sm leading-6 text-fg-secondary">
                    <li>• Title, start time, location, and public description are filled out.</li>
                    <li>• Ticket allocation matches the number of tickets you want to reserve.</li>
                    <li>• Save before publishing so the public page and Door links stay in sync.</li>
                  </ul>
                </section>
              ) : null}

              {!creating && isDraftEvent(effective?.status) && canPlanEvents(role) ? (
                <section className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
                  <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Publish checklist</p>
                  <h2 className="mt-2 text-2xl font-bold text-fg-primary">Before you publish</h2>
                  <ul className="mt-4 space-y-3 text-sm leading-6 text-fg-secondary">
                    <li>• Confirm the public title and description read well on mobile.</li>
                    <li>• Check the start time, location, and ticket allocation.</li>
                    <li>• Make sure the event is saved before you open the public page.</li>
                  </ul>
                </section>
              ) : null}

              {event && currentWorkspace?.id === event.workspaceId && currentWorkspace.role === 'owner' ? (
                <EventTemplatesPanel key={`templates:${event.id}:${isDraftEvent(event.status)}`} event={event} form={form} notices={notices}
                  onApplied={(updated) => {
                    const updatedForm = formFromEvent(updated);
                    setEvent(updated);
                    setForm(updatedForm);
                    setInitialForm(updatedForm);
                  }} />
              ) : null}

              {!creating && isPublishedEvent(effective?.status) ? (
                <section className="rounded-panel border border-status-success/20 bg-status-surface-success p-6">
                  <p className="text-xs uppercase tracking-[0.2em] text-status-success">Live event</p>
                  <h2 className="mt-2 text-2xl font-bold text-fg-primary">{canPublishEvents(role) ? 'Next step: end of night' : 'This show is live'}</h2>
                  <div className="mt-4 space-y-3 text-sm">
                    {effective.publicUrl ? (
                      <a className="block break-all border border-stroke-subtle bg-surface-inset px-4 py-3 text-fg-primary underline-offset-4 hover:underline" href={effective.publicUrl}>
                        Public page: {effective.publicUrl}
                      </a>
                    ) : null}
                    {canWorkDoor(role) ? (
                      <a className="block break-all border border-stroke-subtle bg-surface-inset px-4 py-3 text-fg-primary underline-offset-4 hover:underline" href={`/door/${effective.id}`}>
                        Door URL: /door/{effective.id}
                      </a>
                    ) : null}
                    <div className="rounded-2xl border border-stroke-subtle bg-surface-inset px-4 py-3 text-fg-primary">
                      Reserved {effective.reservedCount} · Checked in {effective.checkedInCount}
                    </div>
                    {canPublishEvents(role) ? (
                      <>
                        {dirty ? <p className="text-sm text-status-warning">Save your changes before ending the night.</p> : null}
                        <CloseEventButton key={effective.id} event={effective} disabled={actioning || saving || dirty} onClose={() => void handleEndOfNight()} />
                      </>
                    ) : null}
                  </div>
                </section>
              ) : null}

              {event && postponed ? (
                <section className="rounded-panel border border-status-warning/20 bg-status-surface-warning p-6 text-sm leading-6 text-fg-secondary">
                  <p className="text-xs uppercase tracking-[0.2em] text-status-warning">Next steps</p>
                  <h2 className="mt-2 text-2xl font-bold text-fg-primary">This show is postponed</h2>
                  <p className="mt-2">
                    {canReviewApplications ? 'Email your guests and crew from this page. Set the new date here once you have it, or cancel the show.' : 'An owner can set the new date or cancel the show.'}
                    {event.pricingMode !== 'free' && canManageFinance ? ' If a guest does not want to wait, refund them under Paid tickets.' : ''}
                  </p>
                </section>
              ) : null}

              {event && canReviewApplications && (postponed || isPublishedEvent(event.status)) ? (
                <>
                  <EventEmailPanel key={`${event.status}-email:${event.id}:${event.startsAt}:${event.timeZone}`} eventId={event.id} about={postponed ? 'postponement' : 'move'} notices={notices} />
                  <MoveShowPanel key={`move:${event.id}:${event.startsAt}:${event.endsAt}:${event.timeZone}:${event.status}`} event={event} dirty={dirty} disabled={actioning || saving} onMove={(move) => void handleMoveShow(move)} />
                  {postponed ? null : <PostponeShowPanel title={event.title} paid={event.pricingMode !== 'free'} disabled={actioning || saving} onPostpone={() => void takeShowOff('postpone')} />}
                  <CancelShowPanel title={event.title} paid={event.pricingMode !== 'free'} disabled={actioning || saving} onCancel={() => void takeShowOff('cancel')} />
                </>
              ) : null}

              {event && isCancelledEvent(event.status) ? (
                <section className="rounded-panel border border-status-danger/20 bg-status-surface-danger p-6">
                  <p className="text-xs uppercase tracking-[0.2em] text-status-danger">Next steps</p>
                  <h2 className="mt-2 text-2xl font-bold text-fg-primary">This show is cancelled</h2>
                  <div className="mt-4 space-y-3 text-sm leading-6 text-fg-secondary">
                    <p>
                      {canReviewApplications ? 'Email your guests and crew from this page.' : 'Guests are told when an owner emails them from this page.'}
                      {event.pricingMode !== 'free' && canManageFinance ? ' Refund guests under Paid tickets before you close the event, because a later refund does not change its report.' : ''}
                    </p>
                    {canReviewApplications ? (
                      <>
                        {dirty ? <p className="text-status-warning">Save your changes before closing the event.</p> : null}
                        <CloseEventButton key={event.id} event={event} disabled={actioning || saving || dirty} onClose={() => void handleEndOfNight()} />
                      </>
                    ) : null}
                  </div>
                </section>
              ) : null}

              {event && !closed && !event.cancelledAt && canPlanEvents(role) && (event.canUploadImage || event.imageUrl) ? (
                <EventPicturePanel key={`picture:${event.id}`} event={event} disabled={saving || actioning} notices={notices} onSaved={setEvent} />
              ) : null}

              {event?.cancelledAt && canReviewApplications ? <EventEmailPanel key={`cancellation-email:${event.id}:${event.timeZone}`} eventId={event.id} about="cancellation" notices={notices} /> : null}

              {!creating && effective && !isClosedEvent(effective.status) ? (
                <section className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
                  <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Actions</p>
                  <div className="mt-4 flex flex-col gap-3">
                    {isDraftEvent(effective.status) && role && !canPublishEvents(role) ? <p className="text-sm leading-6 text-fg-secondary">An owner publishes the event once it is ready.</p> : null}
                    {isDraftEvent(effective.status) && canPublishEvents(role) && dirty ? <p className="text-sm text-status-warning">Save your changes before publishing.</p> : null}
                    {isDraftEvent(effective.status) && canPublishEvents(role) ? (
                      <button className="btn-primary door-action px-4 text-left justify-start" type="button" onClick={handlePublish} disabled={actioning || saving || dirty}>
                        Publish public page
                      </button>
                    ) : null}

                    {effective.publicUrl ? (
                      <a className="btn-secondary door-action px-4 text-left justify-start" href={effective.publicUrl}>
                        Open public URL
                      </a>
                    ) : null}

                    {isCancelledEvent(effective.status) || postponed || !canWorkDoor(role) ? null : (
                      <a className="btn-secondary door-action px-4 text-left justify-start" href={`/door/${effective.id}`}>
                        Open Door
                      </a>
                    )}
                  </div>
                </section>
              ) : null}

              {creating && hasWorkspace ? (
                <section className="rounded-panel border border-stroke-subtle bg-surface-panel p-6">
                  <p className="text-xs uppercase tracking-[0.2em] text-fg-muted">Workspace link</p>
                  <p className="mt-2 text-sm leading-6 text-fg-secondary">Create the event here first. An owner then publishes it from its own page.</p>
                  <a className="btn-secondary mt-4 inline-flex px-4 text-sm" href="/workspace">
                    Back to workspace
                  </a>
                </section>
              ) : null}
            </aside>
          </div>

          {/* Operational panels get full width so their forms and lists stay readable. */}
          <div className="gap-6 lg:columns-2 [&>*]:mb-6 [&>*]:break-inside-avoid">
              {event && currentWorkspace?.id === event.workspaceId && (currentWorkspace.role === 'owner' || currentWorkspace.role === 'organizer') ? <TechSheetsPanel key={event.id} eventId={event.id} event={event} /> : null}
              {event && currentWorkspace?.id === event.workspaceId && (currentWorkspace.role === 'owner' || currentWorkspace.role === 'organizer') ? <AvailabilityPollsPanel eventId={event.id} draft={isDraftEvent(event.status)} disabled={dirty || saving || actioning} onChoose={handleChoosePollOption} /> : null}
              {event && closed ? (
                <EventReportPanel key={`report:${event.id}:${reportVersion}`} eventId={event.id} notices={{ setError: setReportError, setMessage }} onDenied={setReportAccessDenied} />
              ) : null}

              {event && canManageFinance ? (
                <PaymentProblemsPanel key={`payment-problems:${event.id}`} eventId={event.id} notices={notices} />
              ) : null}

              {event && canManageFinance ? (
                <PaidTicketsPanel key={`paid-tickets:${event.id}:${event.cancelledAt ?? ''}`} eventId={event.id} paid={event.pricingMode !== 'free'} cancelledAt={event.cancelledAt} closed={closed} notices={notices} />
              ) : null}

              {event && currentWorkspace?.id === event.workspaceId && (currentWorkspace.role === 'owner' || currentWorkspace.role === 'organizer') ? (
                <FreeTicketsPanel key={`free-tickets:${event.id}`} eventId={event.id} fixed={closed || event.cancelledAt !== null} notices={notices} />
              ) : null}

              {effective ? <EventFinanceLinesPanel eventId={effective.id} allowed={canManageFinance} /> : null}

              {event && closed ? (
                <SettlementPanel key={`settlement:${event.id}`} eventId={event.id} canManage={canManageFinance} cancelled={event.cancelledAt !== null} notices={notices} onDenied={setSettlementAccessDenied} />
              ) : null}

              {roles !== null && event ? (
                <EventRoleSetupPanel key={`${event.id}:${canReviewApplications}:${closed}`} eventId={event.id} roles={roles}
                  allowed={canReviewApplications && !closed}
                  onCreated={role => setRoles(current => [...(current ?? []), role])} />
              ) : null}

              {roles !== null && event ? (
                <RoleApplicationsPanel key={`applications:${event.id}`} eventId={event.id} roles={roles} canReview={canReviewApplications} notices={notices}
                  onReviewed={() => {
                    setNotificationsVersion((current) => current + 1);
                    setRosterVersion((current) => current + 1);
                  }} />
              ) : null}

              {event ? (
                <ParticipantRosterPanel key={`roster:${event.id}:${rosterVersion}`} eventId={event.id} notices={notices} onLoaded={setParticipants} />
              ) : null}

              {event ? (
                <StaffingBoardPanel key={`staffing:${event.id}:${event.startsAt}`} eventId={event.id} timeZone={event.timeZone} canManage={canManageStaffing} roles={roles ?? []} assignees={staffingAssigneeOptions}
                  notices={notices} onChanged={() => setNotificationsVersion((current) => current + 1)} />
              ) : null}

              {event && canViewActivity ? (
                <NotificationActivityPanel key={`notifications:${event.id}:${notificationsVersion}`} eventId={event.id} notices={notices} />
              ) : null}

              {event && canViewActivity ? <ReminderActivityPanel key={`reminders:${event.id}`} eventId={event.id} notices={notices} /> : null}

              {event && closed ? <EventArchivePanel key={`archive:${event.id}`} event={event} canManage={canManageArchive} notices={notices} /> : null}

              {event && currentWorkspace?.id === event.workspaceId ? (
                <EventCommitmentsPanel key={`commitments:${event.id}`} event={event} canManage={currentWorkspace.role === 'owner'} notices={notices} />
              ) : null}
          </div>
          </>
        ) : null}
      </section>
    </main>
  );
}
