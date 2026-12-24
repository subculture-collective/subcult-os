# Reported pages

For the person who runs the site. It says what to do when somebody reports a public event
page, for example as a fraud, as harassment or as using their work.

Anyone with an account can make a workspace and publish a show. Each published show has a
page at the site's own address and is listed in Discover.

## Before the first report

Set `REPORT_EMAIL` to an address that somebody reads, without a name around it. Public event
pages and the phone app then say "Report it to …" and open an email with the page's address
in the subject. Without the setting there is no link.

Decide who reads that address, and who may hide a page. The same person can do both.

## When a report arrives

1. Open the page and save a copy of it: a picture of the whole page, its address and the time.
   The organizer can change the text later.
2. Decide whether the page can wait. Hide it first when people could lose money, or when it
   names, threatens or shows somebody who does not want that. Showing it again is easy.
3. Hide it, or ask the organizer about it first.
4. Answer the person who wrote. Say what you did. Do not give them the organizer's address,
   and do not give the organizer theirs.

If somebody is in danger, or a page shows sexual material of a child, contact the police.
Do not copy or pass on such material.

## Hide a page

```sh
docker exec <api container> /app/event-hide -event https://<site>/e/night-market \
  -reason 'Reported as a copy of another show. Write to <address> to have it checked.'
```

```json
{"id":"…","title":"Night Market","status":"published","hiddenReason":"Reported as …","workspaceBlocked":false,"changed":true}
```

`-event` takes the page's address, the last part of it or the event's ID. The workspace
**reads the reason** on its event page, so do not name the person who reported it. It can
have 500 characters.

While a page is hidden:

- its address answers like one that does not exist, and Discover does not list it;
- nobody can get a ticket, pay for one, apply for a role or have a lost ticket sent again there;
- someone who was already on the payment page can still pay, and then has a valid ticket;
- tickets that guests have still open and still give entry. Reminders, refunds and emails
  about the show work as before;
- the workspace can do everything else, but publishing or editing the event does not bring
  the page back.

The command writes `event.hidden` with the reason to the audit log. Running it again with
another reason replaces the reason.

Then tell the organizer. The app sends no email about it:

```sql
select p.email, m.role from events e
join workspace_members m on m.workspace_id = e.workspace_id
join people p on p.id = m.person_id
where e.id = '<event id>' and m.role = 'owner';
```

Say which page is hidden and why, what they can change, and where they can answer. If guests
paid, say that refunds on the event page still work, and that an owner can cancel the show.

## Show it again

```sh
docker exec <api container> /app/event-hide -event <address or id> -show
```

This writes `event.shown` to the audit log. The page is back at the same address. If the
command answers `"workspaceBlocked":true`, the page stays hidden until the block of the
workspace is lifted.

## Block the whole workspace

Hiding one page does not stop the workspace: the organizer can publish another show. Look at
its other events before you decide:

```sql
select id, title, status, public_slug, hidden_reason from events
where workspace_id = (select workspace_id from events where id = '<event id>') order by created_at;
```

Block the workspace when the problem is who runs it and not one page, for example when it
sells tickets for shows that do not exist, or when it invites strangers:

```sh
docker exec <api container> /app/workspace-block -event https://<site>/e/night-market \
  -reason 'Several guests report that these shows do not exist. Write to <address> to have it checked.'
```

```json
{"id":"…","name":"Night Market Crew","blockedReason":"Several guests …","changed":true}
```

`-event` takes the address or the ID of any of its events. Use `-workspace <id>` for one
without events. Everybody in the workspace **reads the reason**.

While a workspace is blocked:

- all its public pages are hidden, as above, also those it publishes from now on;
- it cannot invite anyone, ask anyone to subscribe, or schedule or send an announcement.
  Announcements that were due stay where they are, and one that is on its way by email or
  through listmonk stops. What has waited for 23 hours by then is not sent any more;
- its owners cannot create another workspace;
- tickets still give entry, and check-in, refunds, cancelling a show and the emails about
  that still work, so that guests can get their money back.

A block does not cancel a show and refunds nobody. If the shows are not real, ask the owner to
cancel and refund. Payments that went to the site's own Stripe account you can also refund in
Stripe yourself.

It also does not close anybody's account. Anyone can make a new one with another address, so
closing it would stop nobody. The owners may already have other workspaces:

```sql
select w.id, w.name, w.blocked_reason, p.email from workspace_members m
join workspaces w on w.id = m.workspace_id
join people p on p.id = m.person_id
where m.role = 'owner' and m.removed_at is null and m.person_id in (
  select person_id from workspace_members where workspace_id = '<workspace id>' and role = 'owner')
order by w.created_at;
```

To lift the block:

```sh
docker exec <api container> /app/workspace-block -workspace <id> -lift
```

The pages are back at the same addresses, except those that `event-hide` hid. **Announcements
that became due in the meantime are sent at once**, so ask the organizer to cancel the ones
that no longer make sense first; cancelling works while the workspace is blocked.

The audit log records `workspace.blocked` with the reason, and `workspace.unblocked`.

## What neither of them does

- **It does not delete the picture.** An uploaded picture keeps its own address, which works
  for anyone who has it. `events.image_url` holds that address. To remove the file, delete the
  object with that path from the public media bucket with the storage's own tool. Keep a copy
  if the report may become a legal matter.
- **It does not take back what left the site**: emails, posts in other places, and records
  that the workspace published through a linked account. A post that was already approved for
  a Backline channel is still delivered there.

## What to keep

Keep the report, your copy of the page, the output of the command and your answers together,
outside this repository. They name people, so delete them when they are no longer needed. The
audit log keeps the times and the reasons.
