-- Give every ticket held for a checkout an end time, and keep the exact request
-- sent to the provider, so an attempt with an unclear outcome can be settled by
-- repeating it under its stored idempotency key. The request contains the guest's
-- ticket link and is cleared when the attempt ends. Attempts from before this
-- version keep null in both columns.
alter table payment_checkout_attempts
  add column hold_expires_at timestamptz,
  add column provider_request jsonb;
