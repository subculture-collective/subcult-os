# Operator alerts

For the person who runs the site. It says what each alert means and what to do about it.

`/app/ops-status` in the API image reports what is stuck. It only reads the database, and
it prints counts and times, never an address, a name or an ID:

```sh
docker exec <api container> /app/ops-status
```

```json
{"problems":[{"check":"mail_waiting","count":2,"oldest":"2026-01-02T03:04:05Z"}]}
```

An empty list means that nothing is stuck. The command fails only when it cannot tell: the
database does not answer, or it has another schema than the image. It does not check that
the site answers. Watch `/api/ready` from another machine for that.

## Set up the alerts

`scripts/ops-alert.py` runs the command and sends a message to an [ntfy](https://ntfy.sh)
topic. Run it every five minutes on the host of the API container, for example from a
systemd timer:

```sh
NTFY_URL=https://ntfy.example NTFY_TOPIC=alerts NTFY_TOKEN=… \
  scripts/ops-alert.py /var/lib/ops-alert/state.json docker exec <api container> /app/ops-status
```

- A waiting problem is told once, again after each day that it lasts, and once when it clears.
- For `mail_given_up` and `payment_problem`, each new one is told.
- A status check that fails three times in a row is told too. A release makes it fail once.
- A message that could not be delivered is sent again by the next run.

To test the delivery, give it a command that prints a made-up problem and another state file:

```sh
… scripts/ops-alert.py /tmp/ops-alert-test.json echo '{"problems":[{"check":"test","count":1,"oldest":"now"}]}'
```

## What each check means

### `mail_waiting`

An email was due more than 15 minutes ago. Sign-up, password recovery and ticket emails are
probably waiting too.

1. Look at the log of the mail worker. `mail provider refused our key, account or sender` means
   that the account at the provider needs attention. The mail is kept.
2. If the worker is not running, start it. It needs `MAIL_DELIVERY_ENABLED=true`.
3. If only old mail waits, it may belong to a provider that is no longer selected. The worker
   never sends that.

Verification and recovery links expire, so people may have to ask for another one. See
[transactional email](transactional-email.md).

### `mail_given_up`

The provider refused an email, or the app stopped trying because it could no longer tell whether
the email went out. One is often a mistyped address. Several at once point to the provider: read
its log, and do not send the same emails again before you know what happened to them. For a
cancelled or moved show, the event page lists the addresses that got nothing.

### `announcement_waiting`

An announcement was due more than 15 minutes ago. The worker that sends announcements is
probably not running: it is `email-deliver -announce -watch`, in the `announcement-workers`
profile. See [announcements](../development/announcements.md).

### `checkout_unsettled`

A guest's checkout ended more than 30 minutes ago, and the app still does not know whether they
paid. The ticket holds a place until it does. The API asks Stripe again every few minutes.

1. Look for Stripe errors in the API log, and check Stripe's status page.
2. Check that the key in `STRIPE_SECRET_KEY` still works.

### `refund_unanswered`

Someone asked for a refund more than 30 minutes ago, and the app does not know whether Stripe
made it. The app does not ask again by itself. The event page offers **Finish the refund** to the
workspace's owner and finance members. That cannot pay the guest twice, so ask one of them to
press it. If it fails again, look for Stripe errors as above.

### `refund_held`

Stripe has held a refund for more than three days, usually because the Stripe balance is too
low. Add money to the balance of the account that made the sale; for an organizer's own account,
tell the organizer. See [ticket refunds](../development/ticket-refunds.md).

### `payment_problem`

Stripe reported something that a person has to decide: a dispute, a refund that failed, or a
payment that matches no ticket. The event page lists it with the reason and Stripe's event ID,
for people who handle money in that workspace. They also get
[an email](../development/ticket-refunds.md#who-is-told-about-a-payment-problem) when they
have to act. Check that someone answers a dispute in Stripe before its deadline.

Some problems belong to no event. Find those with:

```sql
select id, outcome_reason, processed_at from payment_webhook_events
where outcome = 'anomalous' and event_id is null order by processed_at desc;
```

### `unlink_waiting`

Someone unlinked an AT Protocol account more than an hour ago, or in the last week the app gave
up on it, and the access was not revoked at their server. Run `atproto-revoke`, or its worker in
the `atproto-workers` profile. If it keeps failing, that person can revoke the access on their
own server.
