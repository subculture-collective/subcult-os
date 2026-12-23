-- #250: someone who handles money can say that a payment problem has been dealt with.
-- It changes no ticket and tells the provider nothing.
alter table payment_webhook_events
  add column handled_at timestamptz,
  add column handled_by_person_id uuid references people(id),
  add constraint payment_webhook_events_handled_check
    check ((handled_at is null) = (handled_by_person_id is null));
