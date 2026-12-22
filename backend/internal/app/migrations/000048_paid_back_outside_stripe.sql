-- #231: when a refund failed at Stripe for good, the organizer pays the guest back another
-- way and says so here. That is a row of its own with the status 'paid_back', so it is
-- never taken for money that Stripe returned.
alter table ticket_refunds
  drop constraint ticket_refunds_status_check,
  drop constraint ticket_refunds_check,
  add constraint ticket_refunds_status_check
    check (status in ('requested', 'held', 'succeeded', 'failed', 'paid_back')),
  add constraint ticket_refunds_check
    check (provider_refund_id is not null or status in ('requested', 'failed', 'paid_back'));
