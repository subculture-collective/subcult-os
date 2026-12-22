-- #226: refunds of a ticket's payment, whether asked for here or made in Stripe. A
-- refund can wait for money in the account, and can fail after Stripe reported it as
-- made, so the ticket changes only when refunds that returned the whole payment are
-- 'succeeded'. No row exists for refunds made before this version.
create table ticket_refunds (
  id uuid primary key default gen_random_uuid(),
  ticket_id uuid not null references tickets(id) on delete cascade,
  -- Null when the refund was made in Stripe.
  requested_by_person_id uuid references people(id) on delete set null,
  provider_refund_id text unique,
  amount_cents integer not null check (amount_cents > 0),
  -- 'requested' until Stripe answers; 'held' while Stripe has not paid it out.
  status text not null check (status in ('requested', 'held', 'succeeded', 'failed')),
  -- Why it is held, or why it failed.
  reason text,
  created_at timestamptz not null default clock_timestamp(),
  updated_at timestamptz not null default clock_timestamp(),
  check (provider_refund_id is not null or status in ('requested', 'failed'))
);

create index ticket_refunds_ticket_idx on ticket_refunds (ticket_id, created_at desc);

-- Two clicks, or two people, share one request.
create unique index ticket_refunds_one_request_idx on ticket_refunds (ticket_id) where status = 'requested';
