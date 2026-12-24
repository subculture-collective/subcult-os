# Link previews of shows

When somebody shares the link of a show, the other app shows a preview. It reads the preview from tags in
the head of the page and does not run the page's script, so the server has to put the tags of that show
there.

## What the preview says

| Tag | Content |
| --- | --- |
| Title | The title of the show, after "Cancelled:", "Postponed:" or "Past show:" when that applies |
| Description | Time, place and the start of the public description, at most 300 characters |
| Picture | The [picture of the show](event-pictures.md), or the picture of the site |
| Address | The readable address, also for a link that has the event's ID |

- The time is in the time zone of the show and names it. A show without a time zone has no time in its
  preview, as in a ticket email, because the wrong hour is worse than none.
- A postponed show says "No new date yet".
- A draft, a [hidden page](../runbooks/reported-pages.md) and an address without a show get the general
  preview of the site. So does a closed show, because its organizers can withdraw what they published.

## How it works

1. `web/scripts/prerender.mjs` makes `event.html` from `index.html`. It puts the general tags in a block
   and adds an include after it.
2. For `/e/<show>` and `/public/events/<show>`, nginx serves `event.html` and asks the API for
   `/api/public/events/<show>/link-preview` ([`web/nginx.conf`](../../web/nginx.conf)).
3. The API answers with the tags ([`link_preview.go`](../../backend/internal/app/link_preview.go)). With
   any other answer, or none after two seconds, nginx uses the general tags and the page loads as usual.

Only letters, digits and hyphens from the address go into the request to the API. The request has no
cookies or other headers of the visitor.

`scripts/check-web-image.sh` checks the built image, with the API and without it. The Vite development
server does not do any of this, so its pages always have the general tags. Once the page has loaded,
`web/src/seo.ts` sets the title and the address again in the browser.

Other apps keep a preview for hours or days. After a change to a show, a link that was already shared can
show the old text for that long.
