-- #219: a full refund made in Stripe marks the ticket refunded. A refunded
-- ticket admits nobody and no longer holds a place. The webhook ledger records
-- the refund as its own outcome.
alter table tickets drop constraint tickets_payment_status_check;
alter table tickets add constraint tickets_payment_status_check
  check (payment_status in ('free', 'pending', 'paid', 'cancelled', 'refunded'));

alter table payment_webhook_events drop constraint payment_webhook_events_outcome_check;
alter table payment_webhook_events add constraint payment_webhook_events_outcome_check
  check (outcome in ('received', 'fulfilled', 'expired', 'ignored', 'anomalous', 'refunded'));
