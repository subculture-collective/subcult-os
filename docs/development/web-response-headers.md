# Response headers and visitor statistics

The web image sends these headers with every page and file, and with an API answer that goes through
it. They are in [`web/nginx.conf`](../../web/nginx.conf), and `scripts/check-web-image.sh` checks them
on the built image. The API sends `X-Content-Type-Options` itself, because a server in front of both can
ask it directly. `os.subcult.tv` does that.

| Header | What it does |
| --- | --- |
| `Content-Security-Policy` | Scripts, fonts and requests only from the site itself. Pictures also from other `https` addresses. No other site can show a page in a frame |
| `X-Content-Type-Options` | A browser does not guess what a file is |
| `Referrer-Policy` | Other sites do not learn the address of a page. It can hold a ticket code |
| `Permissions-Policy` | No page can ask for the camera, the microphone or the location |
| `Strict-Transport-Security` | For a year after a visit, a browser opens the site only over `https` |

Consequences for the code:

- An inline script does not run, and neither does a script from another address. Put a script that
  must run before the page is drawn in `web/public`, as `appearance.js` does.
- The Vite development server does not send these headers. To try a change to them, build the image.
- A `location` with an `add_header` of its own needs `add_header_inherit merge`. Without it that
  location loses all the others.
- A server in front of the image can still add a script to the pages. It works when its address is
  on the site itself.

## Visitor statistics

This repository has no visitor statistics. The server that hosts the site adds Rybbit to every page.
It counts visits, and it can record what people see, click and copy.

So private pages switch it off. They are the pages that nginx serves from `private.html`: signing in,
tickets, invitations, the door, polls, and everything for an organizer or crew. They load
`no-statistics.js`, which sets Rybbit's own off switch before Rybbit starts.

The public pages, Discover and the page of an event, keep the statistics. The block that shows a guest
their new ticket has the class `rr-block`, which Rybbit leaves out of recordings, and text that is
copied from it is not reported. Give the same class to anything else on a public page that belongs
to one person.
