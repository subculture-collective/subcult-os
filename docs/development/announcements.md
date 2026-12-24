# One scoped announcement channel and delivery worker (SIGNAL-01, Issue #24)

Status: one channel decision, migration 000014, draft/preview/schedule/cancel/list/get
endpoints, dispatch, and a synthetic grant/schedule/withdraw/dispatch/send
journey implemented 2026-09-24. Since 2026-12-24 a page of the website covers
the list of people, drafts, scheduling and results (#316). This is the first
(and, per the decision below, only) code path that enqueues an
`email_outbox` row with `purpose = 'announcement'`.

## The page

`/workspace/{workspaceID}/announcements`, for owners and organizers:

- **Who gets them.** An organizer types the address of a person who asked for
  announcements. That person gets one email and is on the list only after
  confirming in it (see [`consent.md`](consent.md)). The organizer can take
  anybody off the list.
- **Write one.** A subject of up to 150 characters and a plain text of up to
  10,000. The page says that advertising needs the sender's postal address.
- **Drafts and scheduled.** Before scheduling, the page says when the
  announcement goes out and how many people would get it now. Times are in the
  time zone of the browser.
- **Sent.** How many emails were sent, wait, were stopped or failed.

Backline and listmonk are set up on `/workspace/{workspaceID}/announcement-channels`.

## Channel decision

**Verified email through the existing Resend outbox is the one channel
this slice implements.** No SMS provider, push channel or social DM
automation is added.

Rationale: email is the only channel in this codebase that already has,
implemented and covered by local tests, each component an announcement send needs — a consent
grant type (`consent_grants`, CONSENT-01), a delivery ledger with bounded
retries and terminal states (`email_outbox`, transactional-email.md),
suppression (`email_suppressions`), and a provider adapter
(`internal/mail`, Resend). Adding SMS would mean a second consent flow
(a new `channel` value, a new verification/withdrawal credential) and a
second per-message cost basis, for a channel with no observed pilot
demand yet. Building a second channel before the first one has been used
(see "Live sending" below) would be speculative work against unverified demand — the same reasoning
`consent.md`'s "What this is not" section applies to marketing sends in
general.

## Cost basis

`ANNOUNCEMENT_UNIT_COST_CENTS` (default `0`) is a per-recipient cost
estimate used only to compute `estimated_cost_cents` (recipient count ×
unit cost) for preview and reporting. It is observed operator-supplied
configuration, not a number this slice invents: the default `0` means
"cost unknown," not "free." It never gates whether an announcement
dispatches, and it is never sent to the provider.

## Model (migration 000014)

- **`announcements`** — one row per drafted, scheduled or dispatched
  announcement. `status` is forward-only: `draft` → `scheduled` →
  `dispatching` → `dispatched`, or `draft`/`scheduled` → `cancelled`.
  `recipient_count`, `withheld_count` and `estimated_cost_cents` are all
  zero until dispatch actually runs; they are never estimated or
  persisted at schedule time, because the real audience is only known at
  dispatch (see "Dispatch" below).
- **`announcement_deliveries`** — links an announcement to each
  `email_outbox` row it produced (`announcement_id`, `outbox_id`,
  `recipient_address`). It carries no delivery outcome, retry count or
  suppression state of its own: those are read from
  `email_outbox.delivery_status` by joining through `outbox_id`, so
  provider truth is never duplicated. A unique index on `outbox_id`
  reflects that dispatch enqueues exactly one outbox row per allowed
  recipient.
- **`consent_withdraw_tokens`** — one random token hash per dispatched
  message, linked to its consent grant. No raw token is stored here.

## Withdraw link

Dispatch generates a fresh random token with the existing `newToken`
helper, stores its hash in `consent_withdraw_tokens`, and appends the
recipient's `/consent/withdraw?token=...` link to the message, after a line
that names the workspace and says why the person gets the email. The token
hash and outbox row commit in the same transaction. The public withdrawal
endpoint accepts either the original verification token or a message token.
It withdraws only the grant that issued that token.

Later dispatches retain earlier token hashes. Session-secret rotation
therefore does not invalidate links in delivered or queued announcements.
The raw token exists in the outbox body until the existing mail delivery
retention rules clear that body. Token hashes remain until their grant is
deleted; bounded token retention is a follow-up.

## API

All new routes are under
`/api/workspaces/{workspaceID}/announcements`, behind the new
`manage_announcements` permission (owner and organizer — see
[`authority-model.md`](authority-model.md)).

- **`POST .../announcements`** — draft. Body `{subject, body}`, both
  required: a subject of at most 150 characters, which is kept on one line, and
  a body of at most 10,000. Never resolves an audience or enqueues anything.
- **`PATCH .../announcements/{id}`** — new words for a draft, with the same
  body and limits. Scheduling approves the words, so anything but a draft is
  `409`.
- **`GET .../announcements/{id}/preview`** — returns `{subject, body,
  recipientCount, estimatedCostCents}`. `recipientCount` is the current
  count of verified, unwithdrawn `announcement`-purpose grants for the
  workspace whose address is not currently suppressed; `estimatedCostCents
  = recipientCount * ANNOUNCEMENT_UNIT_COST_CENTS`. Never returns an
  address. This count can change between preview and dispatch — that is
  expected; dispatch re-derives it fresh (see below), it never trusts a
  preview snapshot.
- **`POST .../announcements/{id}/schedule`** — body `{scheduledFor}`
  (RFC3339). Requires a future timestamp; a past or present timestamp is
  `400`. Sets `status = scheduled`. Allowed from `draft` or an
  already-`scheduled` row (reschedule).
- **`POST .../announcements/{id}/cancel`** — allowed only while `draft`
  or `scheduled`; `409` once dispatch has started (`dispatching` or
  `dispatched`) or if already `cancelled`. Records `cancelled_at` /
  `cancelled_by_person_id`.
- **`GET .../announcements`** / **`GET .../announcements/{id}`** — list
  and get, each including `deliveryStatusCounts`: outcome counts (e.g.
  `{"accepted": 12, "withheld_consent": 1}`) joined from
  `email_outbox.delivery_status` via `announcement_deliveries` — counts
  only, never a recipient address.

## Dispatch

A `-announce` mode on `backend/cmd/email-deliver` (`RunAnnouncementDispatch`,
`backend/internal/app/announcement_dispatch.go`) claims due, `scheduled`
announcements with `for update skip locked`, one at a time, each fully
inside its own transaction:

1. Claim: `scheduled` rows with `scheduled_for <= now()`, oldest first;
   mark `status = dispatching`. Rows of a workspace that the person who runs
   the site has blocked wait until the block is lifted (#275).
2. Re-derive the raw candidate audience fresh, inside the same
   transaction — one verified `announcement`-purpose grant per address,
   preferring its active grant over historical withdrawals.
   This is deliberately not filtered to "currently eligible" in SQL: the
   next step is where withdrawal/suppression are actually decided, so
   that a grant withdrawn between scheduling and dispatch is counted as
   withheld rather than silently vanishing from every count.
3. For each candidate recipient, call `checkSendPermission` (the same
   policy `consent.md` defines and `processEmailDeliveries` already
   calls), using the dispatch transaction connection. A denial (no verified/unwithdrawn
   grant, or suppressed) counts toward `withheld_count` and enqueues
   nothing for that recipient.
4. For each allowed recipient: build the withdraw link (see above),
   append it to the announcement body, enqueue one `email_outbox` row
   with `purpose = 'announcement'` and `workspace_id` set (through
   `enqueueEmail`, the only insert into `email_outbox`, which makes every
   caller state the purpose and refuses an announcement without a
   workspace), and record one
   `announcement_deliveries` row linking it to the announcement.
5. Set `recipient_count` (enqueued), `withheld_count`,
   `estimated_cost_cents` (`recipient_count * ANNOUNCEMENT_UNIT_COST_CENTS`),
   `status = dispatched`, `dispatched_at = now()`, all in the same
   transaction, then commit.

If one announcement fails, its transaction rolls back, so none of its
recipients are enqueued. It stays `scheduled`, the batch goes on with the
other due announcements, and the next batch (30 seconds later with `-watch`)
tries it again. The batch output counts it in `failed` and names the step in
`lastFailure`. Operators see it as "Overdue, not sent" once its time is two
minutes past. A lost database still stops the whole batch.

Actual provider sending stays entirely with the existing
`processEmailDeliveries` worker (`-send`): dispatch only enqueues rows.
Enqueued rows start `held` when `MAIL_DELIVERY_ENABLED` is false (the
default) and `pending` when true, exactly like every other `email_outbox`
insert. `processEmailDeliveries` calls `checkSendPermission` again,
immediately before sending each claimed row (the existing send-time
recheck from `consent.md`), so a grant withdrawn between dispatch and
actual send is still withheld at send time, not just at dispatch time.
Dispatch never contacts the mail provider and never sends live mail in
tests: `MAIL_DELIVERY_ENABLED` stays `false` by default, and the
synthetic journey test below uses a fake sender.

Run it with `email-deliver -announce [-watch] [-limit 1..100]`; `-send`
and `-announce` are mutually exclusive on one invocation (dispatch and
provider sending are separate concerns run as separate batches/workers).
The optional `announcement-workers` Compose profile runs
`email-deliver -announce -watch`, alongside (not instead of) the existing
`mail-workers` profile's `email-deliver -send -watch`.

## Synthetic journey (proof)

`backend/internal/app/announcement_integration_test.go`, run against
disposable PostgreSQL:

- `TestAnnouncementSyntheticJourney` — grants two recipients, confirms
  both, drafts and schedules an announcement into the past-due window,
  confirms preview shows `recipientCount = 2`, withdraws one recipient's
  grant, runs dispatch (`RunAnnouncementDispatch`) and confirms exactly
  one `email_outbox` row with `purpose = 'announcement'` and
  `withheld_count = 1`, then runs the delivery worker
  (`processEmailDeliveries`) with a fake sender and confirms the one
  allowed row is accepted while the withdrawn address never receives
  anything, and confirms the get endpoint's `deliveryStatusCounts`
  reflects the one accepted outcome.
- `TestAnnouncementCancelBeforeDispatchProducesNoRows` — cancelling a
  due, scheduled announcement before a dispatch run claims it produces
  zero `email_outbox` rows and zero dispatch claims; a second cancel is
  `409`.
- `TestAnnouncementRequiresManageAnnouncementsPermission` — a plain
  member (`crew`, no `manage_announcements`) gets `403` from every
  announcement endpoint.
- `TestAnnouncementScheduleRejectsPastAndPresent` — a past `scheduledFor`
  is `400` from the endpoint itself.
- `TestAnnouncementWithdrawLinkTokenWorksThroughPublicRoute` — the
  random withdrawal token from a dispatched message resolves
  through the existing public withdraw route.

## Live sending

The hosted site runs the `announcement-workers` profile since 2026-12-24, at
the owner's decision. Until then this document asked for a tested mail domain
and an approved list of recipients first. Tests still use a fake sender and
never send live mail.

Announcements share the mail provider's limits with sign-in and ticket emails.
The queue sends mailings after all other mail, so a large announcement cannot
hold a ticket back, but it can use up a daily limit that later tickets need.
Check the limit of the provider's plan before a list grows near it.

## Backline channel handoff

An approved (scheduled or dispatched) announcement can also be handed to one
connected Backline channel. Its outcomes appear in `channelHandoffs` on the
get/list responses. See [`backline-handoff.md`](backline-handoff.md).

## listmonk relay

While a workspace has an active listmonk binding, dispatch routes every
recipient of an occurrence through that one listmonk list instead of the
native outbox, never both. Consent is re-derived per recipient, only grants the
binding's consent policy accepts count, and the relay checks consent and
suppression again before each message. The preview reports the path and its
eligible and withheld counts; `listmonkStatusCounts` on the get/list responses
is the listmonk half of the ledger. See [`listmonk-relay.md`](listmonk-relay.md).

## Remaining limits

- No SMS or other second consent channel; `consent_grants.channel` remains
  constrained to `'email'` (unchanged by this slice). The Backline handoff
  posts to a channel, not to individual recipients.
- `ANNOUNCEMENT_UNIT_COST_CENTS` defaults to `0` ("unknown"), not a real
  observed cost; nothing in this slice supplies a non-zero default.
- No public form where people sign up by themselves. An organizer types each
  address.
- No re-send, editing-after-schedule, or per-recipient personalization
  beyond the withdraw link; the body an operator drafts is sent verbatim
  (plus the closing lines) to every allowed recipient.
- No rate limiting or send-window/throttling beyond what
  `processEmailDeliveries`'s existing batch limit and lease already
  provide; a workspace with a very large verified audience dispatches (and
  enqueues) its entire audience in one transaction per announcement.
- No announcement has gone to a real list yet; see "Live sending" above.
