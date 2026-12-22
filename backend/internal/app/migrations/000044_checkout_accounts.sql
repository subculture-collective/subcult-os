-- #225: a checkout is made on the organizer's own account at the provider, or on
-- the platform's. The attempt keeps which one, so that is the account asked about
-- it later, whatever the workspace connects next. Null is the platform's account,
-- where every checkout so far was made.
alter table payment_checkout_attempts
  add column provider_account_id text check (provider_account_id <> '');

create index payment_checkout_attempts_account_idx
  on payment_checkout_attempts (provider_account_id)
  where provider_account_id is not null;

-- True once the workspace has had a ready account of its own. It outlives that
-- account, so paid tickets never go back to the platform's account by themselves.
alter table workspaces add column sells_on_own_account boolean not null default false;

update workspaces set sells_on_own_account = true
where id in (select workspace_id from workspace_payment_accounts where first_ready_at is not null);
