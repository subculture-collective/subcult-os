# Request limits

What stops one person or script from using up the site for everybody else. The limits are fixed in
the code; none is a setting.

| What | Limit | Counted for | Kept in |
| --- | --- | --- | --- |
| Tickets, free and paid | 60 in 10 minutes | the network | memory |
| Tickets, free and paid. A free one still counts after it was cancelled or given back | 10 for each show | the email address | database |
| Sign-ups | 30 in an hour | the network | memory |
| Signing in, confirming an email and recovering an account, together | 100 in 10 minutes | the network | memory |
| Applications for a role | 30 in an hour | the network | memory |
| Wrong passwords | 5 in 5 minutes | the email and the network | memory |
| Wrong passwords from networks where that person has not signed in | 30 in an hour | the email | memory |
| Verification and recovery emails | one a minute, 5 within the life of a link | the account | database |
| Sending a ticket again | one a minute, 5 in 30 minutes | the email and the event | database |
| Lookups at AT Protocol servers: linking an account, and looking at, adding or checking a public record | 60 in an hour | the person | memory |
| Pictures of shows and stage plots | 60 in an hour | the person | memory |
| New workspaces | 10 in an hour | the person | memory |
| Emails that ask an address to confirm it wants announcements | 60 in an hour | the person who adds the addresses | memory |
| The same emails, from all workspaces together | one a minute, 5 in a day | the address | database |
| Answers to an availability poll | 30 a minute | the poll | database |
| Searches and check-ins with a door link | 60 a minute | the link | database |
| Body of a request | 256 KiB; 2 MiB for an import or a notice from another service; 13 MiB with a file | the request | – |

A refused request gets the status 429, a `Retry-After` header and a sentence that says when to try
again. The eleventh ticket of one address gets 409, because waiting does not help. For the last
verification, recovery and ticket emails the answer stays the same as always,
because it must not tell whether an address is known. A body that is too large gets 413.

## Networks

A network is an IPv4 address or an IPv6 `/64`. Many guests can share one: a venue's wifi, or the
customers of a phone company. That is why the limits on tickets and sign-ups are high. They slow a
script down, and they do not make a show safe from one that uses many networks or many addresses.
Owners and organizers see the free tickets on the event page and [can cancel
them](ticket-refunds.md#cancelling-a-free-ticket), which frees the places.

The API takes the address from `X-Forwarded-For`, and only the part that a proxy added. So each proxy
in front of it must add the address that it saw. Requests without a public address count towards no
limit that is counted for the network. Otherwise a proxy that leaves the address out would make
all guests share one limit. Check this after a change to the proxies: the limits on tickets then
silently stop working.

## In memory

The API runs as one process, so counts in memory are complete. A release or a crash clears them,
which gives a script one more round. Running a second API process would double these limits; move
the counts to the database before doing that.

The code is in `public_limits.go`, `login_limits.go` and `request_limits.go` in
`backend/internal/app`.
