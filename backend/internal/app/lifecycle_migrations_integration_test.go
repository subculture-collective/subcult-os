package app

import (
	"net/http"
	"testing"
)

func TestLifecycleActionMigrationUpgradesVersionFifteen(t *testing.T) {
	pool := newMigrationTestPool(t)
	ctx := t.Context()
	migrations, err := loadMigrations(migrationFS)
	if err != nil {
		t.Fatal(err)
	}
	// Construct a genuine v15 database without asking the current binary to
	// accept it as runnable. runMigrations correctly rejects a completed
	// schema below minimumSchemaVersion, so an upgrade fixture records the
	// historical migration ledger directly.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock($1)`, migrationLockID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `create table schema_migrations(version integer primary key,name text not null,checksum char(64) not null,applied_at timestamptz not null default now())`); err != nil {
		t.Fatal(err)
	}
	for _, migration := range migrations[:15] {
		if _, err := tx.Exec(ctx, migration.SQL); err != nil {
			t.Fatalf("apply historical migration %d: %v", migration.Version, err)
		}
		if _, err := tx.Exec(ctx, `insert into schema_migrations(version,name,checksum) values($1,$2,$3)`, migration.Version, migration.Name, migration.Checksum); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if version, err := CurrentSchemaVersion(ctx, pool); err != nil || version != 15 {
		t.Fatalf("pre-upgrade version=%d err=%v", version, err)
	}
	if err := RunMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var actionTable, changeTable bool
	if err := pool.QueryRow(ctx, `select to_regclass('event_lifecycle_actions') is not null, to_regclass('event_lifecycle_changes') is not null`).Scan(&actionTable, &changeTable); err != nil {
		t.Fatal(err)
	}
	if !actionTable || !changeTable {
		t.Fatalf("ledger tables missing after v16 upgrade: actions=%v changes=%v", actionTable, changeTable)
	}
}

func TestLifecycleDispatchMigrationKeepsExistingActionsDraftOnly(t *testing.T) {
	fx := newLifecycleFixture(t)
	eventID := mustString(t, createEvent(t, fx, "Dispatch fixture", 2), "id")
	occurrence := createLifecycleIntentOccurrence(t, fx, eventID)
	payload := lifecycleIntentPayload(occurrence)
	payload["actionKinds"] = []string{"operational_notice", "provider_ticket", "public_record", "refund"}
	intent := mustObject(t, postJSON(t, fx.app, fx.ownerCookie, "/api/events/"+eventID+"/lifecycle-intents", payload, http.StatusCreated).JSON)
	changeID := intent["id"].(string)
	// Reconstruct the exact v24 lifecycle table and ledger in this fixture's
	// disposable schema, retaining its four existing draft actions.
	if _, err := fx.app.db.Exec(t.Context(), `drop table event_money_summaries; alter table payment_checkout_attempts drop column hold_expires_at, drop column provider_request; alter table payment_webhook_events drop column event_id, drop column amount_received_cents, drop column received_currency; drop table event_act_inputs; drop table event_act_tech_sheets; drop table event_input_list_orders; drop table event_availability_answers; drop table event_availability_responses; alter table event_availability_polls drop constraint poll_chosen_option_fk; drop table event_availability_options; drop table event_availability_polls; alter table events drop column ends_at; alter table tickets drop column checked_in_by_door_link_id; drop table event_door_links; drop trigger email_outbox_announcement_path_guard on email_outbox; drop function email_outbox_announcement_path_guard(); drop table announcement_listmonk_deliveries; alter table announcement_deliveries drop column delivery_path; alter table announcements drop constraint announcements_id_delivery_path_key; alter table announcements drop column delivery_path; delete from consent_grants where source = 'kork_receipt'; drop index consent_grants_kork_active_idx; drop index consent_grants_active_idx; alter table consent_grants drop column listmonk_binding_id; alter table consent_grants drop column origin_receipt; create unique index consent_grants_active_idx on consent_grants (workspace_id, channel, recipient_address, purpose) where withdrawn_at is null; drop table announcement_channel_handoffs; drop table announcement_channel_bindings; alter table announcements drop constraint announcements_id_workspace_key; alter table email_outbox drop constraint email_outbox_provider_id_length; alter table email_provider_events drop constraint email_events_provider_id_length; alter table email_outbox drop column provider; alter table email_outbox alter column provider_message_id type uuid using provider_message_id::uuid; alter table email_provider_events alter column provider_message_id type uuid using provider_message_id::uuid; drop table venue_access_place_requests;drop table event_access_revisions; drop table lifecycle_notice_reviews; drop table lifecycle_notice_recipients; drop table lifecycle_notices; alter table event_lifecycle_actions drop column dispatch_approved; drop table event_staffing_claims; drop table event_staffing_claim_roles; alter table event_role_applications drop column applicant_person_id; alter table event_staffing_items drop constraint event_staffing_items_claims_open_timed_shift, drop constraint event_staffing_items_id_event_key, drop column capacity, drop column claims_open, drop column release_cutoff_hours; alter table event_roles drop constraint event_roles_id_event_key; delete from schema_migrations where version>=25`); err != nil {
		t.Fatal(err)
	}
	if err := RunMigrations(t.Context(), fx.app.db); err != nil {
		t.Fatal(err)
	}
	var drafts int
	if err := fx.app.db.QueryRow(t.Context(), `select count(*) from event_lifecycle_actions where change_id=$1 and not dispatch_approved and status='pending' and attempt_count=0`, changeID).Scan(&drafts); err != nil || drafts != 4 {
		t.Fatalf("upgrade changed existing drafts: count=%d err=%v", drafts, err)
	}
}
