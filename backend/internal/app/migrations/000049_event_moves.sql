-- #239: an owner can move a published show to another time. Each row keeps the times
-- before one move, so guests can be told what changed since they got their ticket.
create table event_moves (
  id uuid primary key default gen_random_uuid(),
  event_id uuid not null references events(id) on delete cascade,
  from_starts_at timestamptz not null,
  from_ends_at timestamptz,
  to_starts_at timestamptz not null,
  to_ends_at timestamptz,
  shifts_moved integer not null check (shifts_moved >= 0),
  -- Not now(): the transaction can start long before it gets the event's lock.
  moved_at timestamptz not null default clock_timestamp(),
  moved_by_person_id uuid not null references people(id)
);
create index event_moves_event_moved_at_idx on event_moves (event_id, moved_at);
