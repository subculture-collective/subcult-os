-- #252: an owner can postpone a published show that has no new date yet. Its starts_at
-- keeps the date it was planned for, and event_moves gets a move to no date.
alter table events drop constraint events_status_check;
alter table events
  add constraint events_status_check check (status in ('draft', 'published', 'postponed', 'cancelled', 'end_of_night'));
alter table event_moves alter column to_starts_at drop not null;
