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
{"id":"…","title":"Night Market","status":"published","hiddenReason":"Reported as …","changed":true}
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

This writes `event.shown` to the audit log. The page is back at the same address.

## What hiding does not do

- **It does not stop the workspace.** The organizer can make and publish another event. There
  is no way to block an account yet, so look at the workspace's other events too:

  ```sql
  select id, title, status, public_slug, hidden_reason from events
  where workspace_id = (select workspace_id from events where id = '<event id>') order by created_at;
  ```

- **It does not delete the picture.** An uploaded picture keeps its own address, which works
  for anyone who has it. `events.image_url` holds that address. To remove the file, delete the
  object with that path from the public media bucket with the storage's own tool. Keep a copy
  if the report may become a legal matter.
- **It does not take back what left the site**: emails, posts in other places, and records
  that the workspace published through a linked account.

## What to keep

Keep the report, your copy of the page, the output of the command and your answers together,
outside this repository. They name people, so delete them when they are no longer needed. The
audit log keeps the times and the reasons.
