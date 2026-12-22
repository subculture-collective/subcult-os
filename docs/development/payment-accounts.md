# Organizers' Stripe accounts

A workspace owner can connect the organizer's own Stripe account from the workspace
page (#224). [ADR 0009](../adr/0009-organizers-own-stripe-accounts.md) explains the
choice. Ticket sales do not use the connected account yet; that is #225. Until then
every sale still goes to the platform's account.

Connecting is off unless `STRIPE_CONNECT_WEBHOOK_SECRET` is set. Without that secret
the application would not hear about an organizer's account, so the panel is hidden
and setup answers 503.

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
`account.updated` and `account.application.deauthorized`, and answers 200 to anything
else without storing it. It ignores accounts it does not know, and notices from the
other mode: a live endpoint also receives organizers' test notices. A notice only
prompts a check; its content is not used. If Stripe cannot be asked, the webhook
answers 500 so that Stripe sends the notice again.

## Configuration

In Stripe, under Connect, add an endpoint at
`<PUBLIC_WEB_URL>/api/stripe/connect/webhook` that listens to events on **connected
accounts**, with `account.updated` and `account.application.deauthorized`. Put its
signing secret in `STRIPE_CONNECT_WEBHOOK_SECRET`. It is a different secret from
`STRIPE_WEBHOOK_SECRET`, and neither endpoint accepts the other's notices. The secret
key must be allowed to create and read connected accounts and account links.

Tests use a fake provider and a fake Stripe server. They never call Stripe.
