# ADR 0009: Organizers Take Payments on Their Own Stripe Accounts

## Status

Accepted for the Stripe sandbox, 2026-12-22 (#224). The points under
[Before live payments](#before-live-payments) still need the owner's decision.
This extends [ADR 0002](0002-stripe-payment-provider.md).

## Context

Until #225 every ticket sale went to the one Stripe account in `STRIPE_SECRET_KEY`.
The platform's owner held every organizer's money, had to pay it out by hand,
answer for each dispute and make every refund. `PAID_TICKET_WORKSPACE_IDS` keeps
that to workspaces the owner has agreed to sell for.

The owner wants organizers to be able to refund their guests, as well as the
owner, and expected each organizer to have a Stripe account of their own.

## Decision

A workspace connects one Stripe account through Stripe Connect:

- The organizer has a **full Stripe account**, with their own sign-in, Dashboard,
  payouts and disputes. Stripe collects their identity and bank details on its own
  pages.
- Sales are **direct charges** (#225): the payment is made on the organizer's account,
  and the organizer is the seller on the guest's bank statement and receipt.
- **Stripe takes its fees from the organizer** and covers a balance the organizer
  cannot repay. The platform does neither.
- The platform takes **no fee**.
- Only a workspace owner can connect an account, because it decides where the
  money goes. Finance members can see its state.

This application stores the account's ID, its country and whether it can take card
payments. Stripe's answer decides that state. The browser returning from Stripe, or
the content of a notice, never does.

## Options rejected

- **Keep one platform account and record who is owed what.** Every refund, dispute
  and payout would still go through the owner, who would be holding other people's
  money.
- **Charge on the platform account and transfer the organizer's share.** The
  platform would be the seller, pay Stripe's fees and lose the money when a refund or
  dispute comes after the transfer. Stripe does not allow this together with full
  accounts whose losses it covers.
- **Express or custom accounts.** The platform would support organizers' payments
  itself, and with custom accounts build the pages for identity checks, payouts and
  disputes.
- **Sign in to an existing Stripe account with OAuth.** Stripe recommends its hosted
  onboarding for new platforms. An organizer who already uses Stripe can pick the
  same sign-in there, but the account itself is new.

## Consequences

- An organizer's Stripe data is under their control. They can change metadata on
  their own payments, refund in their Dashboard and disconnect at any time. Notices
  about their account must match our own checkout records before they change a ticket.
- Dashboard type, who pays fees and who covers losses cannot change once an account
  is opened. A different choice later means every organizer connects again.
- Stripe keeps its processing fee when a payment is refunded, so a refund costs the
  organizer that fee.
- Direct charges need each request to name the connected account, so every checkout
  records which one it used. The platform's account and organizers' accounts exist
  side by side until listed workspaces have connected their own.
- Once a workspace has had a ready account of its own, its sales never go back to the
  platform's. If the account stops working, sales stop.
- Stripe signs notices about connected accounts with a different secret, so they have
  their own endpoint.

- Organizers refund on the event page or in their own Dashboard. The platform's owner
  refunds there too once a workspace adds them as a finance member; there is no
  platform-wide role (#226, [ticket-refunds.md](../development/ticket-refunds.md)).

## Before live payments

The owner has to confirm:

1. No platform fee. Adding one later is possible with direct charges.
2. Full Stripe accounts for organizers.
3. The refund policy (#227).
4. Whether any workspace may connect an account and sell, or only approved ones.
5. Stripe's platform profile and Connect terms for the live account.
