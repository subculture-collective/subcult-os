# Organizers' Stripe accounts

A workspace owner can connect the organizer's own Stripe account from the workspace
page (#224). Once that account can take card payments, the workspace's paid tickets
are charged on it (#225). [ADR 0009](../adr/0009-organizers-own-stripe-accounts.md)
explains the choice.

Connecting is off unless `STRIPE_CONNECT_WEBHOOK_SECRET` is set. Without that secret
the application would not hear about an organizer's account, so the panel is hidden
and setup answers 503.

## Where a ticket is charged

| Workspace | New paid tickets |
| --- | --- |
| Its own account is `ready` | Charged on that account |
| It had a ready account and has none now | Not sold |
| Listed in `PAID_TICKET_WORKSPACE_IDS`, never had a ready account | Charged on the platform's account |
| Neither | Not sold |

A workspace that has moved to its own account never goes back to the platform's by
itself, because the money would then reach someone the organizer does not expect;
`workspaces.sells_on_own_account` records the move.
"Not sold" means that a price cannot be set or changed, an event with a price cannot
be published, and a guest who tries to buy is told that tickets are not on sale right
now. Tickets already sold stay valid.

Each checkout keeps the account it was started on in
`payment_checkout_attempts.provider_account_id`; null is the platform's. Payments,
refunds and the end of the hold are matched against that account, whatever the
workspace connects next.

The guest pays on Stripe's page and the organizer is the seller. The organizer can see
the guest's payment details in their own Stripe Dashboard. We send Stripe the event's
title, the price and our own IDs.

A refund goes back from the account that took the payment. An owner or finance member
makes it on the event page, or the organizer makes it in their Stripe Dashboard. See
[ticket-refunds.md](ticket-refunds.md).

Once an account is disconnected, Stripe no longer tells us anything about it:

- Tickets already paid stay valid. They can no longer be refunded from the event page,
  and a refund made in that account afterwards does not cancel the ticket here.
- A ticket whose guest was still at checkout is released when its hold ends. The
  event's payment problems list it as `account_disconnected`, because the guest may
  have paid.

## Setting up

1. The owner chooses a country and presses **Connect Stripe**. Stripe needs the
   country to open an account and cannot change it later.
2. The API stores the request in `workspace_payment_accounts`, commits, and only then
   asks Stripe for the account. A second tab, or a retry after an unclear answer,
   repeats the stored request under its idempotency key and gets the same account.
3. The owner goes to a page at Stripe. The link works once and for a few minutes, so
   it is never stored.
4. Stripe sends them back to `/workspace?workspaceId=…&stripe=back`, and the page asks
   the API to check with Stripe. If the link had expired they come back with
   `stripe=expired` and can open a new one. The page never redirects by itself, which
   could loop.

Stripe receives the workspace's name and country from us. It does not receive an
email address or any guest data.

An account is replaced only if it is disconnected, or if it was opened for another
country and has never been ready. The old account stays in Stripe, unused.

## States

| State | Meaning |
| --- | --- |
| `none` | No account, or a first request whose answer was lost |
| `needs_details` | Stripe is waiting for the organizer |
| `checking` | Stripe is checking what they entered |
| `ready` | The account can take card payments |
| `blocked` | Stripe has not turned on card payments; its Dashboard says why |
| `disconnected` | The account was closed, or the organizer disconnected it |

The state is Stripe's answer about the account's `card_payments` capability. It is
read again when someone presses **Check with Stripe**, when they come back from Stripe,
and when a notice arrives. An answer that was asked for earlier never replaces a later
one. Changes are written to the audit log as
`workspace.payment_account_status_changed`.

Stripe answers 403 both for an account that is closed or disconnected and for a key
that may not read accounts. If every workspace shows `disconnected` at once, check the
key's permissions. The next successful check corrects the state.

## Routes

| Route | Who |
| --- | --- |
| `GET /api/workspaces/{id}/payment-account` | owner, finance |
| `POST /api/workspaces/{id}/payment-account/check` | owner, finance |
| `POST /api/workspaces/{id}/payment-account/setup` | owner |
| `POST /api/stripe/connect/webhook` | Stripe, signed with `STRIPE_CONNECT_WEBHOOK_SECRET` |

The webhook accepts only a notice that names a connected account. It acts on
these notices and answers 200 to anything else without storing it:

- `account.updated` and `account.application.deauthorized` prompt a check of the
  account. Their content is not used.
- `checkout.session.completed` and `checkout.session.expired` count only when we
  started that checkout, for that ticket, on the account that sent the notice.
  Organizers can put any metadata on checkouts in their own account, so the metadata
  alone proves nothing.
- `charge.refunded`, `refund.updated`, `refund.failed` and `charge.dispute.created` are
  matched by asking Stripe which checkout on that account took the payment.

It ignores accounts it does not know, and notices from the other mode: a live endpoint
also receives organizers' test notices. If Stripe cannot be asked, the webhook answers
500 so that Stripe sends the notice again. The platform's endpoint ignores notices
about connected accounts.

## Configuration

In Stripe, under Connect, add an endpoint at
`<PUBLIC_WEB_URL>/api/stripe/connect/webhook` that listens to events on **connected
accounts**, with these eight events: `account.updated`,
`account.application.deauthorized`, `checkout.session.completed`,
`checkout.session.expired`, `charge.refunded`, `refund.updated`, `refund.failed` and
`charge.dispute.created`. Put its signing secret in `STRIPE_CONNECT_WEBHOOK_SECRET`. It is a different secret from
`STRIPE_WEBHOOK_SECRET`, and neither endpoint accepts the other's notices. The secret
key must be allowed to create and read connected accounts and account links, and to
write Checkout Sessions and refunds on them.

If a workspace is listed in `PAID_TICKET_WORKSPACE_IDS`, take it off the list once its
own account sells.

Tests use a fake provider and a fake Stripe server. They never call Stripe.
