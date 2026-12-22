-- #227: an owner can cancel a published show. That ends sales and admission. The event
-- can still be closed afterwards, so cancelled_at keeps saying that it was cancelled.
alter table events drop constraint events_status_check;
alter table events
  add column cancelled_at timestamptz,
  add constraint events_status_check check (status in ('draft', 'published', 'cancelled', 'end_of_night')),
  add constraint events_cancelled_at_check check (status <> 'cancelled' or cancelled_at is not null);
