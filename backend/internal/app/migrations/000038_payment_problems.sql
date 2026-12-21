-- Say which event a payment problem belongs to and what was paid, so the
-- people who handle the event's money can see it and act on it.
-- amount_received_cents and received_currency are set only when the provider
-- reported the checkout as paid. No provider payload is stored.
alter table payment_webhook_events
  add column event_id uuid references events(id) on delete set null,
  add column amount_received_cents bigint,
  add column received_currency text;

create index payment_webhook_events_problems_idx
  on payment_webhook_events (event_id, processed_at)
  where outcome = 'anomalous';
