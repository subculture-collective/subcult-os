# Stripe Local Testing Runbook

Use this runbook to validate paid ticketing locally without browser automation.

## Purpose

Verify the Stripe-backed paid reservation path, webhook fulfillment, and local environment wiring.

## Preconditions

- `subcult-os` stack is running locally.
- `STRIPE_SECRET_KEY` is set in the shell that launches the app or QA command.
- Stripe CLI is installed and authenticated.

## Manual webhook flow

Forward Stripe events to the local API webhook endpoint:

```bash
stripe listen --forward-to localhost:38080/api/stripe/webhook
```

Copy the printed `whsec_...` value into `STRIPE_WEBHOOK_SECRET`.

## Paid checkout test

1. Configure a fixed-price paid Event.
2. Start a paid reservation with `make alpha-qa-paid` or the public UI.
3. Complete Checkout with the Stripe test card:

```text
4242 4242 4242 4242
```

4. Confirm the ticket becomes paid only after the webhook arrives.
5. To test a refund, press **Refund** next to the ticket on the event page, or refund the payment
   in full from the Stripe dashboard. The ticket's payment status becomes `refunded`, the door no
   longer finds it and its place is free again. New sandbox payments are not available for refunds
   at once, so Stripe may hold the refund. Pay with `4000 0000 0000 0077` first to add money that is
   available immediately, or with `4000 0000 0000 5126` to see a refund that fails.

## Connected accounts

To test connecting an organizer's own account, forward notices about connected accounts too:

```bash
stripe listen --forward-connect-to localhost:38080/api/stripe/connect/webhook
```

Put the printed secret in `STRIPE_CONNECT_WEBHOOK_SECRET`, restart the API, and use
**Connect Stripe** on the workspace page. Stripe's setup pages offer test values in a sandbox.
Once the page says the account can take card payments, repeat the paid checkout test. The payment
appears in the connected account, not in the platform's, and is refunded there.
See [payment-accounts.md](../development/payment-accounts.md).

## Rules

- `make alpha-qa` remains the free-ticket QA path.
- `make alpha-qa-paid` skips cleanly when Stripe env vars are missing.
- Do not treat the browser success redirect as fulfillment; the signed webhook is the source of truth.
- A paid reservation first records a local checkout attempt and its Stripe idempotency key. If the provider request times out or saving its response fails, the ticket stays pending and the attempt is marked `unknown`; do not create a second checkout session by hand. The API settles it by repeating the stored request under its idempotency key.
- A ticket is held for 45 minutes. After that the API ends the checkout in Stripe and frees the place. If Stripe says the guest already paid, the ticket is marked paid instead. While Stripe does not answer, the ticket stays held and the API tries again every five minutes.
- A payment that arrives after its ticket was released is listed under the event's payment problems. It is never refunded automatically.
- Subcult OS refunds a ticket only when an owner or finance member asks for it on the event page. Refunds can also be made in the Stripe dashboard. On `charge.refunded`, `refund.updated` or `refund.failed` the API asks Stripe which checkout took the payment and what became of its refunds. Once the whole payment has gone back, and the event has not closed, the ticket is marked `refunded`; see [ticket-refunds.md](../development/ticket-refunds.md). A partial or failed refund, a dispute (`charge.dispute.created`) or a refund made in Stripe after the event closed is listed under payment problems and the ticket is not changed. A refund of a payment no checkout of ours took is recorded as `ignored`. While Stripe cannot be asked, or when the refund arrives before the payment itself is recorded, the API answers with an error so that Stripe sends the notice again.
- The public checkout form sends one opaque purchase-intent key while its purchaser details stay unchanged. A repeat request finds the same durable attempt: a ready attempt returns its saved Checkout URL, while `creating` or `unknown` returns a pending-reconciliation result and makes no provider request. Changing the form starts a new intent.
- The browser keeps that key only for its current page session. Reload recovery, provider idempotency retention windows, and an operator recovery policy remain separate work; a reload must not be presented as a safe automatic retry.
- A signed callback is accepted only when its ticket, checkout attempt, provider session, amount, and currency agree with the durable record. The webhook ledger retains an `anomalous` outcome for mismatches.
- An `anomalous` outcome appears on the event page under Payment problems, for the workspace's owner and finance members only. It shows the reason, the amount received, the ticket when known and the Stripe event ID. Listing a problem refunds nothing, and changes no ticket except for `account_disconnected`, where the ticket was released. The same people get an email when they have to act; see [ticket-refunds.md](../development/ticket-refunds.md#who-is-told-about-a-payment-problem). If the callback names no event we know, the outcome stays in the ledger and no page shows it.
- This runbook uses Stripe test mode only. Automated tests use fakes and must never invoke Stripe, the Stripe CLI, or a retained application database.

## Expected result

Paid reservations should return a Checkout URL, and ticket fulfillment should appear only after Stripe delivers the webhook event.
