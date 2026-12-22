-- #120: a closed show's public money summary. A row exists only while the
-- summary is published. summary is exactly what the public sees; categories is
-- the private choice of category for each amount behind it.
create table event_money_summaries (
  event_id uuid primary key references events(id) on delete cascade,
  revision text not null check (length(revision) = 64),
  categories jsonb not null,
  remainder text not null check (remainder in ('next_show', 'organizers', 'unspecified')),
  summary jsonb not null,
  published_at timestamptz not null default now(),
  published_by_person_id uuid not null references people(id)
);
