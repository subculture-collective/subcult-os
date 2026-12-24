# Database migrations

The current binary requires version 25. Version 15 records durable Stripe checkout attempts before provider creation and preserves accepted webhook outcomes and their ticket/attempt linkage for reconciliation. Version 16 adds lifecycle decision and external-action intent ledgers; it dispatches nothing. Version 17 adds workspace-scoped cultural import preview provenance, normalized candidates, safe parser errors and bounded canonical match hints; it stores no raw CSV and applies no canonical records.

`schema.sql` is the clean version-1 schema. The current binary requires version 25: version 2 adds canonical identities and rotating session families, version 3 removes the empty prototype session table, version 4 adds encrypted AT OAuth request/session persistence, version 5 adds durable revocation, version 6 adds opt-in transactional email delivery, version 7 adds signed feedback receipts and suppression, version 8 adds the minimal cultural model (profiles, places, protected place detail, event occurrences and multi-host occurrence credits; see `docs/development/cultural-model.md`), version 9 adds private event-to-public-occurrence links (see `docs/development/public-links.md`), version 10 widens workspace membership into a granular permission model and adds creator delegations (see `docs/development/authority-model.md`), version 11 adds the allowlisted AT record projection (`at_projection_records`, `at_projection_cursor`, `at_projection_quarantine`; see `docs/development/projection.md`), and version 12 adds the approved-authority allowlist and run ledger for projection backfill/rebuild/reconcile (`at_projection_authorities`, `at_projection_runs`; see `docs/development/projection.md`), version 13 adds verified channel consent grants and a send-time recheck (`consent_grants`, plus `purpose`/`workspace_id` on `email_outbox`; see `docs/development/consent.md`), version 14 adds one scoped announcement channel and delivery worker (`announcements`, `announcement_deliveries`, `consent_withdraw_tokens`; see `docs/development/announcements.md`), version 15 records durable Stripe checkout attempts, version 16 adds the private lifecycle decision/action ledger, and version 17 adds persisted review-only cultural import previews. Version 18 adds the private ended-event archive approval and correction ledger. Version 19 adds explicit import action and rollback provenance for selected canonical occurrences. Version 20 binds optional client purchase intents to durable checkout attempts and stores their accepted checkout URL. Version 21 adds a separate participant-shared requirements field to staffing items, defaulting to empty and independent of operator notes. Add later changes here as gap-free `NNNNNN_name.sql` files.

Version 13 is additive: one new table (`consent_grants`), two new nullable/defaulted columns on the existing `email_outbox` table (`purpose` defaults every existing and legacy row to `'transactional'`; `workspace_id` defaults null), and one widened check constraint on `email_outbox.delivery_status` adding `'withheld_consent'` to the existing set from version 6. No existing row's `delivery_status`, `purpose` or send behavior changes: `checkSendPermission` treats every `'transactional'` row exactly as before. Roll back by rolling back the application only; an old binary ignores the new columns and constraint value and keeps working against this schema, but must not be pointed at a database containing `'withheld_consent'` rows it does not understand as terminal.

Version 12 is additive: two new tables only, `at_projection_authorities` and `at_projection_runs`, neither referenced by any code path predating this change. `at_projection_authorities` gates which DIDs backfill/rebuild/reconcile may fetch from; `at_projection_runs` is an operational ledger (kind, authority, counts, outcome) with no record bodies. Roll back by rolling back the application; stop invoking `-backfill`/`-rebuild`/`-reconcile` on an old binary against this schema, since an old binary does not know about the new tables. No existing table, column or row changes.

Version 11 is additive: three new tables only, none referenced by any existing code path. It stores a read-only mirror of remote AT Protocol records for the three admitted collections; it never writes into the `cultural_*` tables. Roll back by rolling back the application and stopping the `atproto-projection` worker; the new tables stay unreferenced by older code.

Version 9 is additive: one new table, `event_public_links`, with a composite `(event_id, workspace_id)` foreign key back to the existing `events` table, matching version 8's pattern. No existing table, column, row or ticket/staffing/settlement behavior changes. Roll back by rolling back the application only; the new table stays empty and unreferenced by any older code path. Local operations (event editing, occurrences, tickets, staffing) never read this table on their hot path, so a rollback of this feature alone needs no data migration.

Version 8 is additive: new tables only, plus one `unique (id, workspace_id)` constraint added to the existing `events` table so occurrence rows can carry a composite foreign key that rejects a cross-workspace reference at the database level. No existing column, row or ticket/staffing/settlement behavior changes. Roll back by rolling back the application only; the new tables stay empty and unreferenced by any older code path.

Version 10 is additive: `workspace_members.role` widens from `('owner', 'member')` to `('owner', 'organizer', 'finance', 'door', 'crew', 'member')`; every existing row keeps its value and every existing literal `'owner'`/`'member'` call site keeps working, because `'member'` is kept as a permanent legacy alias with the same permissions as `'crew'` rather than being remapped. `expires_at`, `revoked_at` and `revoked_by_person_id` are added to `workspace_members` (all nullable, default absent, so existing rows are unaffected), and the new `creator_delegations` table is empty and unreferenced by any older code path. Roll back by rolling back the application only; do not drop the new columns or table while any revoked/expired membership or delegation record must be retained for audit.

Version 7 is additive. Disable sending before an application rollback; older workers do not enforce the new suppression ledger. Retain feedback and suppression records. Do not downgrade the database or enable an old worker against it.

Version 6 leaves all existing email rows held. An old binary also inserts held rows via the default. Roll back by disabling mail delivery/stopping the worker and rolling back the application while retaining this additive schema. Do not delete the delivery ledger or reset accepted/ambiguous messages to pending. Test migration from version 5 and full replay in disposable schemas before deployment.

Version 14 adds three tables: `announcements`, `announcement_deliveries`, and
`consent_withdraw_tokens`. Delivery rows reference the existing `email_outbox`
ledger; withdrawal tokens store only hashes and reference their consent grant.
An announcement/address uniqueness constraint prevents duplicate deliveries.

The previous binary requires schema version 13 and will reject version 14.
An application-only rollback is therefore insufficient: retain a recoverable
pre-migration database backup before deployment and stop both announcement and
mail workers before restoring it. Do not restore while sending remains enabled.

The application embeds these files, validates a gap-free sequence, hashes every migration, serializes runners with a PostgreSQL advisory transaction lock, and records successful applications in `schema_migrations`. Never edit an applied migration; add the next version.

Version 22 adds the private `occurrence_external_ticket_handoffs` table. It is
keyed to a canonical `event_occurrences` row with workspace/event composite
foreign keys and is not read by any anonymous route in this slice. Roll back
by rolling back the application only; retain configured rows and do not
reinterpret them as provider state, tickets, payments, imports, or publication
evidence.

Prototype compatibility is not automatic. Add a data migration only when a read-only inventory identifies real retained data and the migration has explicit acceptance and rollback evidence.

Versions 2 and 3 deliberately stop when prototype accounts or sessions are present. Inventory and explicitly approve any retained data before designing a migration; do not bypass these guards by deleting rows.

Version 23 adds a workspace-scoped request key to lifecycle decisions. Existing
decisions receive unique keys; owner worklist retries compare the original
decision and action set before checking any newer occurrence revision. These
records remain unexecuted; the migration does not enable a dispatcher.

Version 24 adds finance-only manual event finance lines for budgets, payable
obligations and recorded payments. Corrections append full replacements and
retain their predecessors. Totals use current entries within each category,
direction and currency; ticket-settlement receipts remain separate. The ledger
does not execute payments or prove provider or bank reconciliation.

Version 25 adds `dispatch_approved` to lifecycle actions, default false, and an
index for destination-scoped dispatch. Existing decisions, action payloads and
outcomes remain intact; all existing actions stay draft-only. No runtime adapter
or approval route is enabled. The private worklist API exposes approval, retry
and completion metadata.

A version-24 binary rejects this newer schema. Before deployment, retain a
recoverable pre-migration backup and stop any lifecycle dispatcher before rollback.
This slice installs no dispatcher process. Do not erase action history, change
unknown outcomes to pending, or remove the approval boundary to make an older
application start. Recovery from a backup is a separate qualified operation.

Version 31 adds open-shift self-claim. `event_staffing_items` gains
`capacity` (1–100, default 1), `claims_open` (default false) and
`release_cutoff_hours` (0–720, default 24). Every existing item keeps one
place, stays closed to self-claim, and its existing assignee still occupies
that place. `event_role_applications` gains a nullable `applicant_person_id`,
null for every existing row. New tables `event_staffing_claim_roles` and
`event_staffing_claims` start empty. `event_staffing_items` and
`event_roles` gain `unique (id, event_id)` so composite foreign keys tie each
claim and each eligible-role row to a shift and role of the same event. A version-30 binary rejects this schema;
roll back from a pre-migration backup and do not discard claim rows that
participants rely on. See `docs/development/participant-portal.md`.

Version 32 adds `announcement_channel_bindings` and
`announcement_channel_handoffs` for the Backline announcement handoff (see
`docs/development/backline-handoff.md`), plus a `unique (id, workspace_id)`
constraint on `announcements` for their composite foreign key. It is additive;
no existing row or email behavior changes. The previous binary rejects version
32, so keep a pre-migration backup. Before an application rollback, stop the
`backline-workers` profile and unset `BACKLINE_HANDOFF_URL`/`BACKLINE_HANDOFF_SECRET`
so no handoff is sent or acknowledged while the restored binary ignores the
tables. Retain the binding and handoff rows for audit.

Version 33 adds the listmonk announcement relay (see
`docs/development/listmonk-relay.md`): listmonk columns and a `listmonk`
channel on `announcement_channel_bindings` (whose Discord id columns become
nullable, with a per-channel shape check), the `kork_receipt` consent source
with `listmonk_binding_id` and `origin_receipt` on `consent_grants`,
`announcements.delivery_path` (backfilled to `native` for dispatched rows) with
a path foreign key from `announcement_deliveries`, an `email_outbox` trigger
that refuses an announcement row for a listmonk occurrence, and
`announcement_listmonk_deliveries`. It also narrows `consent_grants_active_idx`
to native grants (`listmonk_binding_id is null`) and adds
`consent_grants_kork_active_idx`, one active Kork grant per (binding, address).
Existing rows keep their behavior.

The previous binary rejects version 33, so the supported rollback is restoring
the pre-migration backup with the `listmonk-workers` profile stopped and
`LISTMONK_URL`/`LISTMONK_API_USER`/`LISTMONK_API_TOKEN` unset. Never run an
older binary against version 33 data with `kork_receipt` rows still active:
its native consent check doesn't know `listmonk_binding_id`, so it would treat
them as native email consent. A hand-written down-step must, in this order,
withdraw (or delete) the Kork grants before the column goes, then restore the
original index (dropping the column also drops both partial indexes):

```sql
drop trigger email_outbox_announcement_path_guard on email_outbox;
drop function email_outbox_announcement_path_guard();
-- Withdrawn rows authorize nothing in any binary, so this keeps them for
-- audit. Delete them instead if they are not needed.
update consent_grants set withdrawn_at = coalesce(withdrawn_at, now()),
  withdrawal_reason = coalesce(withdrawal_reason, 'listmonk_rollback')
  where source = 'kork_receipt';
drop index consent_grants_kork_active_idx;
drop index consent_grants_active_idx;
alter table consent_grants drop column listmonk_binding_id, drop column origin_receipt;
create unique index consent_grants_active_idx
  on consent_grants (workspace_id, channel, recipient_address, purpose)
  where withdrawn_at is null;
```

The migration-rollback tests use the same steps, deleting the Kork rows. Retain the binding and
delivery rows for audit.

Version 34 adds the `participant` workspace role (see
`docs/development/authority-model.md`, participant tier). It widens the
`workspace_members` role check to include `participant` and lets
`workspace_invitations.role` be `member`, `crew` or `participant` instead of
only `member`. Existing rows are unchanged.

The previous binary rejects version 34. To roll back by hand, first move every
participant to a role the older binary knows (or remove them), and delete or
re-role pending non-`member` invitations, then restore both checks:

```sql
update workspace_members set role = 'crew' where role = 'participant';
delete from workspace_invitations where role <> 'member' and accepted_at is null;
update workspace_invitations set role = 'member' where role <> 'member';
alter table workspace_members drop constraint workspace_members_role_check;
alter table workspace_members add constraint workspace_members_role_check
  check (role in ('owner', 'organizer', 'finance', 'door', 'crew', 'member'));
alter table workspace_invitations drop constraint workspace_invitations_role_check;
alter table workspace_invitations add constraint workspace_invitations_role_check
  check (role = 'member');
```

Moving participants to `crew` grants them operator access, so prefer removing
them unless they should become crew.

Version 35 adds event-scoped volunteer door links and ticket link attribution.
Only hashes are stored; a composite foreign key prevents cross-event actors.
Existing person/unknown historical actors are retained. See
[door-links.md](../../../../docs/development/door-links.md) for authority,
retention and rollback. The older API refuses schema 35; use a backup restore
or compatible forward fix, not a ledger downgrade.

Version 36 adds optional event ends and the private availability-poll tables.
Composite foreign keys keep responses/options inside one poll; deleting the
poll or event cascades through answers. Tokens are hash-only. Existing events
receive a null end, and no event time or private coordination row is copied
into a poll automatically. Older binaries refuse schema 36. See
[availability-polls.md](../../../../docs/development/availability-polls.md).

Version 38 adds the event, the amount received and its currency to
`payment_webhook_events`, so an event's owner and finance members can see
payments that could not be matched to a ticket. All three columns are nullable
and existing rows keep null, so a problem recorded before this version does not
appear in the list. An older binary refuses schema 38; use a backup restore or a
compatible forward fix, not a ledger downgrade.

Version 39 adds the end of a checkout's ticket hold and the request sent to the
payment provider to `payment_checkout_attempts`. Both are null for older attempts.
Older attempts without a provider session are not settled automatically. The
request contains the guest's ticket link and is cleared when the attempt ends. A
version-38 binary refuses this schema, so a rollback needs a database restore.

Version 40 adds the function `event_public_slug`, which turns an event's title into
its public address (`/e/night-market`) when the event is published, and gives one
to every event that is published now. The address never changes afterwards. Links that contain the event's ID keep working. Ended events keep
their ID as the address. A version-39 binary refuses this schema, so a rollback
needs a database restore.

Version 41 adds the ticket payment state `refunded` and the webhook outcome
`refunded`. A full refund made in Stripe sets it (#219). A refunded ticket admits
nobody and no longer holds a place. A version-40 binary refuses this schema, so a
rollback needs a database restore.

Version 42 adds `event_money_summaries`, one row for each closed show whose money
summary is public now (#120). Withdrawing the summary deletes the row, and no
existing event gets one. A version-41 binary refuses this schema, so a rollback
needs a database restore. See
[money-summary.md](../../../../docs/development/money-summary.md).

Version 43 adds `workspace_payment_accounts`, one row for each workspace whose
owner has started connecting the organizer's own Stripe account (#224). No
existing workspace gets one, and no ticket or checkout changes. A version-42
binary refuses this schema, so a rollback needs a database restore. See
[payment-accounts.md](../../../../docs/development/payment-accounts.md).

Version 44 adds `provider_account_id` to `payment_checkout_attempts`: the
organizer's Stripe account that a checkout was made on (#225). It is null for the
platform's account, where every earlier checkout was made. It also adds
`sells_on_own_account` to `workspaces`, which becomes true once the workspace's own
account has been ready and then stays true. A version-43 binary refuses this
schema, so a rollback needs a database restore. A binary that old would also ask
the wrong account about tickets sold on an organizer's account.

Version 45 adds `ticket_refunds`: every refund of a ticket's payment that was asked
for on the event page or reported by Stripe, and what became of it (#226). Refunds
made before this version get no row, and no ticket changes. A version-44 binary
refuses this schema, so a rollback needs a database restore. See
[ticket-refunds.md](../../../../docs/development/ticket-refunds.md).

Version 46 adds the event status `cancelled` and `events.cancelled_at` (#227). An owner
can cancel a published show; no existing event changes. A version-45 binary refuses this
schema, so a rollback needs a database restore. See
[event-lifecycle-changes.md](../../../../docs/development/event-lifecycle-changes.md#cancelling-the-show).

Version 47 adds `events.refund_note`, the organizer's note on refunds, and
`tickets.refund_policy`, the policy a guest read when they paid (#227). Both are empty for
existing rows. A version-46 binary refuses this schema, so a rollback needs a database
restore. See
[ticket-refunds.md](../../../../docs/development/ticket-refunds.md#what-guests-are-promised).

Version 53 adds `events.hidden_reason`, which is set while the person who runs the site keeps
an event's public page hidden (#262). No existing event changes. A version-52 binary refuses
this schema, so a rollback needs a database restore, and that binary would show hidden pages
again. See [reported-pages.md](../../../../docs/runbooks/reported-pages.md).
