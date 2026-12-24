# Cancellation and rescheduling (LIFE-01)

Issue #50 was promoted for development by the owner on 2026-09-24 as part of
the #50–71 expansion. This document specifies the coordinated workflow and
identifies what the current code actually enforces. It does not enable refunds,
send notices or publish remote records.

## Current boundaries

`events` owns the private operator plan and ticket allocation. Its states are
`draft`, `published`, `postponed`, `cancelled` and `end_of_night`.
`event_occurrences` owns cultural listing time/place/status, with `scheduled`,
`rescheduled`, `postponed` and `cancelled`.
Several occurrences can point to one operator event. A cancellation of one
listing must not silently cancel the whole event or another host's listing.

Tickets belong to the operator event. The normal event editor refuses a start
time change on a published event after reservations exist. A public occurrence
edit does not change tickets, admission, the operator start time, commitments,
payments, notices or immutable archive snapshots. In particular, the existing
occurrence `cancelled` state is **not an operational event cancellation**.
[Cancelling the show](#cancelling-the-show), [moving it](#moving-the-show) and
[postponing it](#postponing-the-show) are separate actions on the event.

The relevant implementations are `backend/internal/app/cultural_occurrences.go`,
`event_lifecycle.go`, `tickets.go`, `reminders.go`, `notifications.go`,
`commitments.go` and the archive handlers in `event_archives.go`.

## The show's time zone

`events.time_zone` holds the IANA zone of the place where the show happens, such as
`America/Chicago` (#256). `events.starts_at` and `ends_at` stay instants. A new event starts
with the zone of the organizer's browser or phone. Only the website can change it.

- The website and the app show a show's times in its zone and name the zone, for example
  "Jun 13, 2026, 8:00 PM EDT". That covers the public page, Discover, tickets, the money
  summary, the workspace's list of events and the event page. It also covers shifts, the run
  of show, commitments that belong to an event, and the hours of a door link. Emails about a
  show use its zone too, and so do shift reminders and reminders of those commitments.
- All these times are typed in the show's zone, and the form names it. A time that the clocks
  skip is refused. One that they pass twice is the first of the two.
- Events from before migration 52 have no zone. The website and the app show them in the
  reader's zone, and reminders use UTC. Someone who can edit the event can choose its first
  zone until it is closed. That does not move the show, and guests need no email.
- Once a published event has a zone, only an owner changes it, by
  [moving the show](#moving-the-show). A draft can change it freely.
- Choosing an [availability poll](availability-polls.md) option gives an event without a zone
  the zone of that option. Reusing an event copies its zone, and the copy starts a week later
  at the same time on the clock.

Commitments of the workspace itself, and the dates of finance lines and payments, stay in the
reader's zone. The calendar file with someone's shifts gives instants in UTC, which the
calendar shows in its own zone.

## The show in a guest's calendar

The page of a show and the ticket have "Add to calendar" (#290). It opens
`/api/public/events/<show>/calendar.ics`, a calendar file with the title, time, place, public
description and address of the show.

- It has no ticket code and no link to the ticket, because people share their calendars.
- A guest who opens it again after the show moved gets the same entry with the new time. Most
  calendars then update the entry, and some add a second one. Nothing changes by itself: the
  file is a copy, not a subscription.
- A cancelled or postponed show has no calendar file, and the pages do not offer one.

## When the show is over

A published show is over at its end, or 12 hours after its start if it has none. That is
`isOver` in `event_lifecycle.go`, `eventNotOverSQL` beside it, and `showPhase` in the web's
`showTime.ts`. The event stays `published` until its owner runs End of Night, so nothing
depends on somebody remembering to:

- Nobody can get a free or paid ticket. A checkout that was opened before the end can still be
  paid, and an operator can still add a test ticket.
- Discover leaves the show out, and it takes no more role applications.
- The public page still opens. Its status is `over`, it says so, and guests can have a lost
  ticket emailed there.
- The door, door links and reminders do not change.

Moving a published show to a later date puts it back on sale.

## Closing the event

End of Night counts the tickets for the report. After it the door admits nobody else, and
no ticket can be added.

An event does not close while a guest is still paying. The owner's request ends the open
checkouts, normally within six minutes, and asks them to try again. A payment that needs
[somebody's decision](ticket-refunds.md#who-is-told-about-a-payment-problem) does not stop
the closing: its ticket stays pending in the report.

## Cancelling the show

An owner can cancel a published or postponed show on its event page, or with
`POST /api/events/{eventID}/cancel` (#227). Repeating the request changes nothing.
There is no way back: a show that is on again needs a new event.

| Part | What cancelling does |
| --- | --- |
| Ticket sales | Stop at once. The API ends checkouts that were open, normally within six minutes. A guest who pays before that gets a paid ticket and an email that says the show is off, and the ticket joins the list to refund. |
| Door | Admits nobody, also after the event is closed. Earlier check-ins stay. Door links stop working. |
| Public page | Says that the show is cancelled and offers nothing, also after the event is closed. The show leaves Discover. |
| Ticket page | Says that the show is cancelled, and [whether the payment was refunded](ticket-refunds.md#what-the-guest-sees). |
| Role applications and shift claims | Stop. The owner can still decline an application, but cannot accept or confirm one. Assigned crew still see the event, marked as cancelled. |
| Reminders | Shift reminders stop. Reminders of commitments go on, because what was promised may still be owed. |
| Announcements | Do not stop. They are not tied to an event, so cancel a scheduled one yourself. |
| Payments | Nothing is refunded until someone asks. The event page then offers [Refund everyone](ticket-refunds.md#refunding-everyone). |
| Guests and crew | Get no email until an owner asks for it. The event page then offers [an email to each of them](#emailing-guests-and-crew). |
| Listings (`event_occurrences`) | Do not change. Cancel each listing separately. |
| Closing | The owner can still close the event, once no payment is pending. Its report counts no no-shows, but does not say that the show was cancelled. |
| [Public money summary](money-summary.md) | Cannot be published. |

`events.cancelled_at` stays set after the event is closed. The public page, the ticket
page, the door and Refund everyone read it, not the status.

### Emailing guests and crew

An owner emails people from the event page of a cancelled show, also after it is closed
(#232). `GET /api/events/{eventID}/cancellation-email` returns both messages and what
became of them. A `POST` to the same address queues them. The page sends nothing until the
owner has seen the messages and the number of people, and confirmed.

- **Guests** are the addresses with a free, paid or refunded ticket. Each address gets one
  email with a link to each of its tickets. For a paid show it says that the organizer
  handles refunds and that the ticket page shows whether the money was sent back.
- **Crew** are people with an open shift and people accepted for a role. Their email says
  nothing about tickets or payments. Someone who is both a guest and crew gets both emails.
- Asking again reaches only people who were not told, such as a guest whose payment went
  through after the first emails.
- The page counts what was sent and what still waits. It lists addresses whose email was
  refused, bounced or never went out, so the owner can tell those people another way.
- With `MAIL_DELIVERY_ENABLED` off the emails are held and never sent later. The page says so.
- The messages name [the show's time zone](#the-shows-time-zone). The address also takes a
  `timeZone`, for which the page gives the zone of the owner's browser. It is used only for
  an event without one.

The emails stay out of the event's list of notifications, because that list would show
guests' addresses to people who may not see guests. The audit log records
`event.cancellation_emailed` with a count.

## Moving the show

An owner can move a published show to another time on its event page, or with
`POST /api/events/{eventID}/move` (#239). The request holds the new `startsAt`, the new
`endsAt` (without one the show has no end time), `moveShifts` and, to move the show to
another zone, `timeZone`. Repeating the request changes nothing. A change of only the zone
is a move too, but people get no email about it, because the start stays the same.

The new start must be in the future. A draft is edited instead, and a cancelled or closed
show cannot move. A show cannot move once a guest is checked in, because that ticket would
not get them in a second time.

| Part | What moving does |
| --- | --- |
| Tickets | Stay valid with the same code. The ticket page and the app say what the date was when the guest got the ticket. |
| Public page and Discover | Show the new date. The public page also says which date the show was published with. |
| Payments | Do not change. The [refund rules](ticket-refunds.md) let a guest ask for a full refund before the show starts, and someone who handles money makes it. |
| Open checkouts | Go on. A guest who was paying gets a ticket for the new date, and its page says that the date changed. |
| Shifts | With `moveShifts`, open and assigned shifts and tasks move by as much as the start. Completed and cancelled ones do not. Without it all keep their times. |
| Shift reminders | Go out again for a shift that has a new time. |
| Listings (`event_occurrences`) | Do not change. Change each listing separately. |
| Announcements, door links, commitments | Keep their dates. A door link for the old night does not open the new one. |
| Guests and crew | Get no email until an owner asks for it. The event page then offers [an email to each of them](#emailing-people-about-the-new-time). |

`event_moves` keeps the times before and after each move, and who made it. The earlier dates
come from there, and moving a show back to a date makes the note about that date go away.
The audit log records `event.moved`.

An organizer can still edit the start of a published show that has no tickets. That is a
correction, so it is not recorded as a move.

### Shifts when a draft gets another date

Owners and organizers edit the date of a draft, or [use a date from an availability
poll](availability-polls.md). `PATCH /api/events/{eventID}` takes `moveShifts` for this
(#308). When the start changes, open and assigned shifts and tasks move by as much as the
start, and completed and cancelled ones keep their times. The people on them get
[the email about a new time](participant-portal.md#emails-about-a-place). The same goes for a
correction of a published show without tickets. A request that does not change the start
moves nothing and emails nobody.

The event page and the phone app offer this once the start differs from the saved one,
switched on. The end of a draft follows a changed start, so the show stays as long as it was;
on the website, until somebody types another end. The phone has no field for the end. The
audit entry `event.updated` has the number of shifts that moved.

When there is no new date yet, [postpone the show](#postponing-the-show).

### Emailing people about the new time

This works like [the emails about a cancellation](#emailing-guests-and-crew), at
`/api/events/{eventID}/move-email`. It differs in who is told:

- **Guests** are the addresses with a free or paid ticket that know another start than the
  show has now. Someone knows the start from when they got their first ticket, or from the
  last of these emails. The email names that start and the new one, and says that the ticket
  is still valid. For a paid show it adds that the guest can ask for a full refund before
  the show starts.
- **After a postponement** everyone who had a ticket or a role when the show was postponed is
  offered this email, also when the show returns to the date it had. Its page told them that
  there was no date, even if nobody emailed them. Their email says that the show was
  postponed and when it is now.
- **Crew** are the same people as for a cancellation. When someone joined the crew is not
  recorded, so a person who joined after the move is offered an email too.
- Another move can be emailed again. A move that was undone before anyone was told needs no
  email, and one that only changes the end gets none.
- Nobody is emailed once the show has started, is cancelled or is closed.

The audit log records `event.move_emailed` with a count.

## Postponing the show

An owner can take a published show off its date before there is a new one, on its event
page or with `POST /api/events/{eventID}/postpone` (#252). Repeating the request changes
nothing. A draft, cancelled or closed show cannot be postponed, and neither can one with a
guest checked in.

A postponement ends in one of two ways. The owner sets the new date by
[moving the show](#moving-the-show), which can also put it back on the date it had. Or the
owner [cancels it](#cancelling-the-show).

| Part | What postponing does |
| --- | --- |
| Ticket sales | Stop at once, and open checkouts end as for a cancellation. A guest who pays before that gets a paid ticket and an email that says the show is postponed. Sales start again with the new date. |
| Tickets | Stay valid for the new date with the same code. The ticket page and the app say that the show is postponed and when it was planned. |
| Door | Admits nobody, and door links stop working, until there is a date. |
| Public page | Says that the show is postponed and when it was planned. The show leaves Discover until there is a date. |
| Payments | Nothing is refunded by itself. Someone who handles money can refund a guest who does not want to wait. |
| Role applications and shift claims | Stop. The owner can still accept someone who applied before. Assigned crew still see the event, marked as postponed. |
| Shifts | Keep their times until the show moves. |
| Reminders | Shift reminders stop. Reminders of commitments go on. |
| Announcements, commitments and listings (`event_occurrences`) | Do not change. Change each of them yourself. |
| Closing | Is refused until the show has a date or is cancelled. |
| Guests and crew | Get no email until an owner asks for it. The event page then offers [an email to each of them](#emailing-people-about-the-postponement). |

`events.starts_at` keeps the date that the show was planned for. `event_moves` gets a row
without a new start, and the audit log records `event.postponed`. The move that ends the
postponement is recorded as `event.moved` with `wasPostponed`.

### Emailing people about the postponement

This works like [the emails about a cancellation](#emailing-guests-and-crew), at
`/api/events/{eventID}/postponement-email`, while the show is postponed. Guests are the
addresses with a free or paid ticket. Their email names the planned date and says that the
ticket stays valid. For a paid show it adds that a guest who does not want to wait can ask
for a full refund. The email to crew says that they are not needed on that date.

Each postponement can be emailed once per person. Once the show has a date again, the page
offers [the email about the new time](#emailing-people-about-the-new-time). The audit log
records `event.postponement_emailed` with a count.

## Hiding the public page

The person who runs the site can hide one event's public page with the command `event-hide`
in the API image (#262). [Reported pages](../runbooks/reported-pages.md) says when and how.

- `events.hidden_reason` holds the reason. A page is hidden while there is one. It is not a
  status: the event keeps its own, and every other action works as before.
- Guests get the same answer as for an address that does not exist. `publicEventMatch` in
  `tickets.go` leaves hidden events out of the public page, ticket sales, role applications,
  lost tickets and the public money summary. Discover leaves them out too.
- The workspace reads the reason in `hiddenReason` and gets no `publicUrl`. No route changes
  the reason, so nothing the workspace does brings the page back.
- Tickets, the door, refunds, reminders and emails do not look at it.
- The audit log records `event.hidden` with the reason, and `event.shown`, without a person.

The command `workspace-block` does this for all events of a workspace, also later ones (#275).

- `workspaces.blocked_reason` holds the reason. `eventShownSQL` in `tickets.go` leaves out both
  kinds of hidden pages; use it for every public read of an event. An event without a reason of
  its own gives the workspace's reason in `hiddenReason`.
- `refuseIfBlocked` in `workspace_blocking.go` stops what writes to people who are neither
  guests nor members yet: invitations, consent requests and announcements. Call it in every
  new route that does. The dispatch worker passes over the announcements of a blocked
  workspace, and `ops-status` does not report them as late.

## State matrix

Cancelling, moving and postponing the show, above, cover the operator part of a
coordinated cancellation, reschedule or postponement.
The other coordinated actions below are a specification for later implementation.
Occurrence safeguards, the private worklist and notice previews are implemented
as described below.

| Requested change | Public listing | Operator plan and admission | Provider tickets and money | Crew/participant notices | Private archive |
| --- | --- | --- | --- | --- | --- |
| Correct an unpublished draft | Remains unpublished | Edit allowed fields; no implied launch | Preserve provider/payment state | Only to people on a shift that moves along | No mutation |
| Reschedule a listing only | Explicit new instant/zone; `rescheduled` | Unchanged; explain this is listing-only | Unchanged | None implied | No mutation |
| Cancel a listing only | `cancelled`; preserve stable identity and history | Unchanged; other listings unaffected | Unchanged | None implied | No mutation |
| Coordinated reschedule | Preview each affected listing and target time | New revision; explicitly remap affected shifts/reminders; keep tickets identifiable | Reconfirm applicability per provider; never assume free transfer or refund | Separate operational notices with per-audience outcomes | Append correction provenance; retain earlier snapshot |
| Postpone without replacement date | `postponed`; old date remains historical, not a new promise | Explicit sales/admission hold; retain allocation and assignments pending review | Preserve evidence; show provider state as pending/unknown until confirmed | Explain date unknown; do not invent a replacement date | Preserve history |
| Coordinated cancellation | Cancel selected listings with revision checks | Explicit cancellation state blocks new sales and admission; retain prior check-ins | Cancellation and refund are separate actions; pending payments require reconciliation | Queue notices separately; failure must remain visible | Preserve closeout/obligations; cancellation is not settlement |
| Reinstate a cancelled/postponed event | New explicit approval and revision | Recheck capacity, authority, shifts and admission | Reconfirm validity; never undo a completed refund implicitly | New notice; do not retract an already delivered notice | Append correction, never erase history |

For multi-occurrence events, approval must select whether the change affects one
listing or the underlying operator event. No default may silently choose all
linked listings. Existing financial commitments remain obligations until an
authorized correction records a reason; cancelling an event does not mark them
paid, forgiven or refunded.

## Occurrence API safeguards implemented here

`PATCH /api/events/{eventID}/occurrences/{occurrenceID}` accepts two optional
preconditions alongside its existing fields:

- `expectedUpdatedAt`: the exact `updatedAt` returned by the preview/read. A
  malformed timestamp returns 400; an outdated revision returns 409.
- `expectedPublicCid`: the observed public CID. An empty string means no public
  CID was recorded. A mismatch returns 409. This is a comparison against the
  locally recorded CID, not a fresh remote observation or an AT repository CAS.

The final SQL update also compares the loaded revision and CID, so an edit
racing between read and write cannot overwrite the winner. Clients without
preconditions retain their existing API shape, but cannot detect an edit made
before their request began. New preview/approval flows must provide both values
and reload/re-preview after 409. Publication will additionally require the
remote repository's conditional-write check under #19/#20.

The update advances `updatedAt` by at least one microsecond, even if the database
clock repeats or moves backward. It therefore serves as a monotonic edit cursor
for this endpoint, not an exact wall-clock audit timestamp during clock skew.
Audit records retain their separate timestamps.

Creation and editing reject unknown timezones and the process-dependent `Local`
zone. An omitted or cleared zone remains unknown; no venue zone is invented.
Known zones use the Go IANA database, embedded for the minimal runtime image.
Any specified end must be strictly after the start. Invalid retained schedules
must be corrected, or their optional end/zone explicitly cleared, before another
edit succeeds. No historical rows are rewritten by this change.

Times remain RFC3339 absolute instants with explicit offsets, rendered in the
selected zone. They are not parsed as naive wall times. A future wall-time
editor must reject spring-forward gaps and require an offset choice for repeated
fall-back times. It must not silently normalize either case. All-day date-only
calendar export semantics remain part of #22/#59.

Changing start/end automatically marks a scheduled occurrence as rescheduled;
clearing an existing end also counts as a schedule change. Changing dates on a
cancelled/postponed occurrence does not reactivate it. Explicit status changes
remain available through the existing API.

## Private decision and action ledger

Migration 000016 adds the private tables for cancellation and reschedule
decisions and their action drafts. The owner worklist below is the only code
that writes them. Nothing carries out an action: no code claims one, calls a
provider, writes a public record or issues a refund. Listing notices have their
own tables and delivery path, described later in this document.

A decision's event belongs to its recorded workspace, and only an active owner
can record one. Snapshots and payloads have size limits, but the database does
not make a snapshot immutable, so a changed plan needs a new decision rather than
an edit to a recorded one.

Migration 000025 adds `dispatch_approved`, which defaults to false. The worklist
only creates drafts and shows the flag as false. An unused, tested dispatcher
for approved actions was removed in #180, because nothing called it; Git history
has it. The columns it used, including the lease, retry and provider reference
columns, remain. Code that starts to carry out actions should arrive with its
first caller and follow the rules at the end of the next section.

## Private operator worklist

Owner-only `GET` and `POST /api/events/{eventID}/lifecycle-intents` expose the
ledger as a private, `Cache-Control: private, no-store` worklist. A decision
must name an existing occurrence in that event and submit its exact
`updatedAt` and recorded public CID. The server locks the event, validates an
active owner again inside the transaction, locks the occurrence, and rejects a
stale revision or CID with 409. It derives the decision snapshot and bounded
action payload itself; callers choose only from the four ledger action kinds.
URLs, provider credentials, recipients, notice content, refund amounts, and
provider responses are not accepted by this route.

The request carries a UUID `decisionKey`. Retrying the same key returns the
same decision only when its workspace, event, occurrence revision, decision,
reason, owner, and action kinds are identical; a changed binding is 409. A
newer decision can supersede only `pending` and `retryable` drafts. `running`,
`unknown`, succeeded, and failed actions retain their existing state; unknown
work still requires destination reconciliation. The worklist UI labels every
decision as recorded and keeps provider/publication/refund drafts separate from
explicit notice queue approval.

A coordinated change needs one private change record with actor, workspace,
reason, scope, old/new values, revision and approval digest. Persist the local
decision and its action intents atomically. Each affected destination then has
its own action record: public record write, provider ticket change, operational
notice, and any separately approved refund. A failure in one action cannot
cause the others to be silently replayed.

Use stable action identity and states `pending`, `running`, `succeeded`,
`retryable`, `unknown`, `failed` and `superseded`. Record bounded attempts,
next-attempt time, sanitized failure category and provider reference. `unknown`
means a timeout may have occurred after success; reconcile by provider identity
before retrying. Fence stale worker claims and recheck current permission and
change revision at dispatch. A newer approved change supersedes unsent older
notices; delivery already accepted by a provider requires a correction notice.

Notice delivery never controls whether cancellation was recorded. The operator
must see cancellation recorded with notice delivery pending/failed. Ticket and
crew recipients must derive from their operational relationship, not from an
announcement audience or an inferred marketing grant. Keep announcement consent
and suppression enforcement intact; operational notice policy and recipient
selection need their own reviewed implementation.

## Listing-change notice preview

Owner-only `POST /api/events/{eventID}/lifecycle-intents/{changeID}/notice-preview`
accepts `audiences` containing `ticket_holders`, `assigned_crew`, or both. It
requires an approved decision with an operational-notice action, a still-active
original owner, and the exact saved listing revision and recorded CID. The
listing must already be cancelled or rescheduled to match the decision. A
superseded decision, stale revision/CID or missing CID condition returns 409.
The response is private and must not be cached.

The server renders the listing name and, for rescheduling, its start/end/zone.
The message explains that it concerns the listing only; tickets, payments,
refunds, crew assignments and the operator plan remain separate. Private
reasons, application messages and staffing notes do not enter its template.

Ticket recipients have a reserved/checked-in ticket with free, pending or paid
payment status. Crew recipients have an assigned staffing item and either active
workspace membership or an accepted/confirmed application for this event.
Addresses are normalized and deduplicated. Suppressed addresses remain visible
as withheld candidates. Invalid addresses or more than 500 distinct recipients
block review. Contacts and announcement-consent audiences are not consulted.

A SHA-256 digest binds the content, revision/CID, sorted audience selection,
normalized recipient addresses, source identities and suppression state from
one repeatable-read snapshot. It is a review fingerprint, not a sending grant.
Future approval must recompute it under its own locks. The worklist clears its
preview when audiences/event change and clears private state on access denial.

The preview endpoint writes no ledger or outbox rows and dispatches no actions.

## Listing notice approval and outcomes

Owner-only `POST /api/events/{eventID}/lifecycle-intents/{changeID}/notice`
accepts a UUID `requestKey`, the exact `previewHash` and the reviewed audiences.
It accepts no caller-supplied recipients or message. The transaction locks the
event, decision, active owners and occurrence, rebuilds the preview, and rejects
changed content, relationships or suppression with 409. Approval atomically
writes the notice, per-recipient ledger, outbox rows and a succeeded local queue
action. The queue action's success means enqueueing completed; provider delivery
has separate state. Superseding a decision leaves that receipt intact and blocks
further sending through the worker's authority recheck.

Exact request-key replay returns the same notice before checking later listing
changes. A changed request binding conflicts. One notice per decision and per
workspace/occurrence revision prevents a new identity from blindly resending an
uncertain earlier message. Original decision-key replay still compares only its
original draft action set. Zero recipients block approval; a suppressed recipient
gets a withheld ledger row without an outbox row.

Eligible messages use transactional purpose and the existing mail worker.
Sending-disabled approvals create held rows. Enabling mail delivery does not
release existing held rows. Enabled sending retains the configured Resend,
sender and webhook-secret requirements; automated qualification uses fake
provider functions and no live credentials. Announcement consent is unchanged.

Immediately before each provider call, the worker rechecks both owners, decision
status, exact occurrence revision/CID/status, approved message/outbox binding,
and the chosen ticket or crew relationship/email. Existing suppression applies
independently. First-attempt authority denial clears the body and records
`withheld_authority`. Denial after an earlier attempt records `quarantined`;
acceptance may already be uncertain, so it never asserts that the notice stayed
unsent. Database errors retain the lease/body for recovery. Retries preserve the
same outbox identity and the existing eight-attempt/23-hour bounds.

Owner-only `GET` on the notice route returns its approved content and recipient
statuses, attempt counts and feedback. It excludes provider identifiers, leases
and idempotency keys. Provider `accepted` and feedback `delivered` remain separate
facts; `pending` or `quarantined` can retain unknown earlier acceptance. The UI
preserves request identity across a lost approval reply, requires a new preview
after 409, clears private state on access denial, and can inspect existing
outcomes after supersession.

Migration 000026 adds the immutable notice/recipient ledgers and the authority
withholding state. Prior held messages and draft actions remain unchanged.
Older binaries reject a newer schema; rollback needs a qualified pre-migration
recovery path. Live provider delivery remains a separate qualification gate.

## Private notice review log

`POST /api/events/{eventId}/lifecycle-intents/{changeId}/notice/reviews` records
an owner observation for an existing queued notice. It accepts a UUID
`requestKey` and a nonblank `note` of at most 2000 characters. Current owner
authority is checked under the event and membership locks. Reviews are allowed
after decision supersession so owners can inspect earlier outcomes and plan a
correction. They do not require the original approver to remain the reviewer.

The server snapshots recipient email, queue status, attempt count and delivery
feedback in one SQL statement. The snapshot is the state observed when the
note was saved; it may differ from what the browser displayed before saving.
The review and an audit entry commit together. The endpoint only appends
reviews: it never changes queue state, starts a provider call, retries a message,
or asserts delivery from an owner's note. Exact request-key replay by the same
owner for the same notice and note returns the original review. A changed
binding returns 409. The browser retains the key across uncertain responses.

Owner-only notice responses include the review log with timestamps and frozen
recipient outcomes, using `private, no-store`. Provider identifiers, request keys
and internal actor identifiers remain excluded. Access denial clears private
client state. Status guidance distinguishes a first pending attempt from a
pending retry, and calls for provider reconciliation before correcting an
uncertain acceptance. Provider feedback remains separate from these notes.

Migration 000027 adds the review table without changing existing notice,
recipient, action or outbox rows. Schema 27 requires the matching API and worker
binaries. A provider-backed unknown-outcome reconciliation workflow remains
unfinished; this log records follow-up work without resolving that uncertainty.

## Refund gate

Automatic refunds stay unavailable until #53 supplies provider test-mode
evidence and an explicit operator-approved policy covering eligibility,
amount/currency, fees, partial refunds, timing, disputes and responsibility.
An event status edit never issues a refund. Preserve payment, cancellation and
refund as separate facts. Do not mark a refund complete from a queued request
or assume a timeout means failure.

## Acceptance evidence and remaining work

| Boundary | Executable check | Coverage |
| --- | --- | --- |
| Stale local revision and recorded CID | `TestOccurrenceLifecycleRejectsStalePreview` | 409; prior accepted state survives |
| Two edits approved against one revision | `TestOccurrenceLifecycleConcurrentPreviewHasOneWinner` | Exactly one success and one conflict |
| Clock moves backward | `TestOccurrenceLifecycleRevisionAdvancesAfterClockRollback` | Edit cursor advances strictly; old preview rejected |
| Invalid zone/interval and DST instants | `TestOccurrenceLifecycleValidatesSchedule`; `TestEventOccurrenceDSTChicagoRoundTrip` | Invalid inputs rejected; spring/fall instants preserved |
| Moving the show | `TestMovingAShowKeepsItsTicketsAndSaysWhatChanged`; `TestOnlyAPublishedShowCanMove` | Tickets and payments stay; open shifts and their reminders follow; guests see the earlier date; no move after a check-in |
| Shifts of a draft | `TestShiftsMoveWithTheDateOfADraft` | Open shifts follow the new start only when asked; completed and cancelled ones stay; each holder gets one email; a poll date works the same |
| The show's time zone | `TestEveryoneIsToldWhereAShowHappens`; `TestHelpersAreToldWhereAShiftHappens`; `TestOnlyAnOwnerChangesTheZoneOfAPublishedShow` | Pages, emails and reminders get the zone; the first zone does not move the show; later only a move changes it |
| Postponing the show | `TestPostponingAShowKeepsItsTicketsForTheNewDate`; `TestOnlyAPublishedShowCanBePostponed`; `TestPostponingAShowEndsOpenCheckouts` | Sales, admission and open checkouts end; tickets and payments stay; the show returns to its date or gets a new one |
| Emails about a postponement and the date after it | `TestOwnerEmailsPeopleAboutAPostponementAndTheDateAfterIt` | Each person gets one email per postponement and one about the new date, also when that is the old date |
| Listing cancellation isolation | `TestOccurrenceLifecycleCancellationPreservesPrivateState` | Private event/ticket rows and email queue unchanged; date correction stays cancelled |
| Cancelling the show | `TestCancellingAShowStopsSalesAndAdmission`; `TestOnlyAPublishedShowCanBeCancelled`; `TestCancellingAShowEndsOpenCheckouts`; `TestAClosedCancelledShowStaysCancelled` | Sales, admission and open checkouts end; tickets and payments keep their state |
| Listing reschedule isolation | `TestEventOccurrenceRescheduleDoesNotChangeTickets` | Existing ticket identity/admission state retained |
| Actual remote stale CID | Future #19/#20 conditional-write test | Not implemented |
| Upgrades keep the ledger tables and leave old actions as drafts | `TestLifecycleActionMigrationUpgradesVersionFifteen`; `TestLifecycleDispatchMigrationKeepsExistingActionsDraftOnly` | Disposable DB; no code carries out an action |
| Owner worklist revision/CID, idempotency, authorization and unsent supersession | `TestLifecycleIntentHTTPIsOwnerOnlyFencedAndDraftOnly`; `TestLifecycleIntentSupersedeOnlyStopsUnsentActions` | Owner-only draft visibility; stale revision/CID and changed/replayed decision keys are rejected, while `running` work stays visible for reconciliation |
| Listing notice content, audience, digest, access and revision checks | `TestLifecycleNoticePreviewRecipientsPrivacyAndDigest`; `TestLifecycleNoticePreviewAuthorityRevisionAndLimits`; `TestLifecycleNoticePreviewAssignedCrewAndSavedStatus` | Real handlers against disposable DB; preview does not enqueue or dispatch |
| Notice approval, replay, concurrent requests, rollback and upgrade | `TestLifecycleNoticeApprovalReplaySuppressionAndStaleDigest`; `TestLifecycleNoticeConcurrentApprovalHasOneBatch`; `TestLifecycleNoticeApprovalRollsBackEveryQueueRow`; `TestLifecycleNoticeMigrationPreservesLegacyMailAndDrafts` | Atomic local queue; exact replay; one batch per revision; retained legacy rows |
| Notice worker authority, ticket/crew relationship checks, stable retries and feedback | `TestLifecycleNoticeDeliveryWithholdsChangedAuthority`; `TestLifecycleNoticeDeliveryRechecksCrewRelationships`; `TestLifecycleNoticeDeliveryRetryAndFeedbackStaySeparate` | Synthetic provider calls only; no live delivery proof |
| Actual operational notice delivery/reconciliation | Future approved-recipient provider journey and reconciliation workflow | Live provider qualification and operator reconciliation controls remain open |
| Payment/refund ambiguity | Future #53 provider test-mode journey | Not qualified |

Focused commands, inside the installed disposable database test environment:

```sh
cd backend
go test -race ./internal/app -run 'TestOccurrenceLifecycle|TestEventOccurrence' -count=1 -v
go test -race ./internal/app -run 'TestLifecycle(Action|Intent|Dispatch)' -count=1 -v
```

Run `make verify` and the full disposable `make test-db` gate before delivery.
Migrations 000016, 000023 and 000025 are required for the private action ledger,
stable decision-key retries and the unused dispatch approval flag. This owner
worklist records draft, unexecuted
intents; approved listing notices have their separate local queue and mail
worker route. It does not change a public record, issue a refund or cancel the show. #50 remains open for live provider
qualification, reconciliation controls and the wider coordinated workflow.
