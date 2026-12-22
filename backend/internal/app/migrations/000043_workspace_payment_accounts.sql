-- #224: the organizer's own account at the payment provider, one per workspace.
-- provider_idempotency_key, display_name and country are the request that opens
-- the account. They stay as sent, so repeating it returns the same account
-- instead of opening a second one. provider_account_id is null until the
-- provider has answered. status is what the provider last told us.
create table workspace_payment_accounts (
  workspace_id uuid primary key references workspaces(id) on delete cascade,
  provider text not null default 'stripe' check (provider = 'stripe'),
  provider_idempotency_key text not null unique,
  display_name text not null,
  country text not null check (country ~ '^[A-Z]{2}$'),
  provider_account_id text unique check (provider_account_id <> ''),
  status text not null default 'needs_details'
    check (status in ('needs_details', 'checking', 'ready', 'blocked', 'disconnected')),
  checked_at timestamptz,
  first_ready_at timestamptz,
  created_by_person_id uuid not null references people(id),
  created_at timestamptz not null default now(),
  check (provider_account_id is not null or (status = 'needs_details' and checked_at is null and first_ready_at is null))
);
