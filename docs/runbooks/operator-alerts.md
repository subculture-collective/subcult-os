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

## Who answers

- **The person who runs the site** gets every alert and sees that somebody deals with it. Before
  they go away, they add another person to the ntfy topic and tell them where this page is.
- **The owner and finance members of a workspace** decide about its money: refunds, disputes and
  payments that match no ticket. They get an email about a payment problem. The person who runs
  the site only checks that somebody answers it.
- **The organizers of a workspace** decide whether an announcement is sent again, because a second
  try can reach people twice.

When an alert needs a change to the code, open an issue. This repository is public, so leave out
names, addresses, IDs and anything that would help an attacker.

## Set up the alerts

`scripts/ops-alert.py` runs the command and sends a message to an [ntfy](https://ntfy.sh)
topic. Run it every five minutes on the host of the API container, for example from a
systemd timer:

```sh
NTFY_URL=https://ntfy.example NTFY_TOPIC=alerts NTFY_TOKEN=… \
  scripts/ops-alert.py /var/lib/ops-alert/state.json docker exec <api container> /app/ops-status
```

- A waiting problem is told once, again after each day that it lasts, and once when it clears.
- For `mail_given_up`, `announcement_undelivered` and `payment_problem`, each new one is told.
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
4. An announcement to more than about a thousand people takes longer than 15 minutes. That is
   normal, and the other emails do not wait for it.

Verification and recovery links expire, so people may have to ask for another one. See
[transactional email](transactional-email.md).

### `mail_given_up`

The provider refused an email, or the app stopped trying because it could no longer tell whether
the email went out. One is often a mistyped address. Several at once point to the provider: read
its log, and do not send the same emails again before you know what happened to them. For a
cancelled or moved show, the event page lists the addresses that got nothing.

### `announcement_waiting`

An announcement was due more than 15 minutes ago. A worker is probably not running, or cannot
reach the other service:

- `email-deliver -announce -watch`, in the `announcement-workers` profile, starts each announcement.
  See [announcements](../development/announcements.md).
- `backline-handoff -watch`, in the `backline-workers` profile, passes one to a
  [Backline channel](../development/backline-handoff.md).
- `listmonk-relay -watch`, in the `listmonk-workers` profile, sends one through
  [listmonk](../development/listmonk-relay.md). It needs `MAIL_DELIVERY_ENABLED=true`.

### `announcement_undelivered`

Backline or listmonk refused an announcement, or did not say what happened to it. For listmonk the
count is one for each recipient. Nothing is sent again by itself.

1. Read the reason in the column `last_error`. `invalid_signature`, or a code that ends in `401` or
   `403`, means that the key or secret is wrong or no longer has access. Many at once point to the
   service; a single one is often a bad address.
2. Look at the channel, or in listmonk's log, whether the message arrived.
3. Tell the organizers. The page “Use Backline or listmonk”, linked from their announcements page, shows
   the state and offers a retry, except for a message that was refused or is too old. Backline posts a retried message
   once; listmonk can send it twice.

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

### `sign_in_failures`

There were 50 or more failed sign-ins in the last hour. The app already stops guesses: after five
wrong passwords for one account from one address, and after 30 in an hour for one account from
addresses it does not know. This many mean that somebody tries several accounts, or that something
is wrong with signing in.

1. See whether they try accounts that exist. A row without `person_id` was an unknown address.

   ```sql
   select person_id is null as unknown, count(*), count(distinct person_id) from auth_audit_events
   where event_type = 'login_failed' and created_at > now() - interval '1 hour' group by 1;
   ```

2. The proxy in front of the site knows where the requests come from. Block the address there if
   it is one or a few.
3. See whether somebody got in. This lists the accounts with several failures and then a sign-in:

   ```sql
   select f.person_id, count(*) from auth_audit_events f
   where f.event_type = 'login_failed' and f.created_at > now() - interval '1 day'
     and exists (select 1 from auth_audit_events s where s.person_id = f.person_id
                 and s.event_type = 'login_succeeded' and s.created_at > f.created_at)
   group by 1 having count(*) >= 5;
   ```

   People also forget their passwords, so ask them. If it was not them, they should reset the
   password: that signs out every device.
4. If people say that they cannot sign in with the right password, look at the API log and at what
   was released last.

### `projection_behind`

The copy of public AT Protocol records has not moved for more than an hour, although
`AT_PROJECTION_ENABLED` is `true`. The public stream carries events all the time, so silence means
that the worker is not running or cannot reach it. Nothing is lost while the stream still holds the
events that were missed.

1. Look at the log of `atproto-project -run`, in the `atproto-projection` profile, and start it if
   it is not running. It continues where it stopped.
2. If the stream no longer goes back far enough, fill the gap with a
   [backfill](../development/projection.md).
3. If the site should not follow the stream, set `AT_PROJECTION_ENABLED=false`.
