# Ticket refunds

A workspace's owner and finance members see the event's paid tickets on the event
page, with each guest's name and email, and can refund one (#226). A refund returns
the whole payment to the card. Partial refunds are made in Stripe.

The money goes back from the account that took the payment, whichever account the
workspace sells on now. Stripe does not return its processing fee.

## What guests are promised

Every paid event has a refund policy (#227). It is one set of rules, the same for all
organizers, plus an optional note from the organizer:

> If the show is cancelled, the organizer refunds you in full. If its date or venue
> changes, your ticket stays valid, or you can ask for a full refund before the show
> starts. In any other case the organizer decides.

The rules are the constant `refundRules` in `backend/internal/app/refund_policy.go`. They
are a proposal for the Stripe sandbox. The platform's owner decides on the wording before
real payments start.

An owner or finance member writes the note on the event page, up to 500 characters. It
can say how to reach the organizer and when else guests get their money back. It can be
changed while tickets sell. Reusing a closed event copies it, but event templates do not
hold it.

The guest reads the policy above the button that starts the payment, and again beside
Stripe's Pay button. The ticket keeps the text as it was then, in `tickets.refund_policy`,
and shows it in the ticket email and on the ticket page. A later change applies only to
tickets sold after it. Free tickets, and paid tickets from before schema 47, have no
policy.

The app does not refund anybody because of the policy. An owner or finance member asks for
each refund.

## When a ticket changes

`ticket_refunds` holds every refund that was asked for here or reported by Stripe.
Only refunds that Stripe reports as paid out count towards the ticket:

| Refund | Ticket |
| --- | --- |
| `requested`: Stripe has not answered yet | Stays valid |
| `held`: Stripe accepted it but has not sent the money, often because the account's balance is too low | Stays valid |
| `succeeded`, for the whole payment | Becomes `refunded`: the door refuses it and its place is on sale again |
| `succeeded`, for part of the payment | Stays valid |
| `failed` | Does not change |

A refund only moves down this list, so an answer that arrives late cannot undo a
newer one. A refund can fail after it succeeded. The ticket then stays `refunded`,
because its place may have been sold.

After an event has closed a guest can still be refunded, but the ticket, report and
settlement keep their figures. The [public money summary](money-summary.md) subtracts
the refund.

When a notice from Stripe brings a partial or failed refund, or one made in Stripe
after the event closed, the event's payment problems list it as `partly_refunded`,
`refund_failed` or `refunded_after_close`. The list of paid tickets shows a refund
however the API learned of it.

### Who is told about a payment problem

When a problem needs a decision, the workspace's owner and finance members also get an
email. It says what happened and what to do, links to the event page and gives Stripe's
reference. It does not name the guest. Each problem is emailed once, in the transaction that
records it.

| Problem | Emailed |
| --- | --- |
| `disputed`, `refund_failed`, `account_disconnected` | Always |
| A payment that arrived and has no ticket waiting for it | Always |
| A checkout where no money arrived | Never |
| `partly_refunded`, `refunded_after_close` | Never: someone made that refund on purpose |

A problem that names no event we know is emailed to nobody. The
[operator alerts](../runbooks/operator-alerts.md) count it.

### Marking a problem as handled

Someone who handles money can mark a problem as handled on the event page, and can put it
back: `POST /api/events/{eventID}/payment-problems/{problemID}/handled` with
`{"handled": true}` or `false`. Handled problems are folded away with who marked them and
when. A second person who marks the same problem does not replace the first. The audit log
records `event.payment_problem_handled` and `event.payment_problem_reopened`.

It is only a note for the people who handle money. It changes no ticket, tells Stripe
nothing and does not change what the operator alerts count.

### What the guest sees

The guest's ticket page follows the money, not only the ticket:

- A refund that Stripe paid out shows as refunded, also when the event had closed and the
  ticket kept its figures.
- When a refund of a `refunded` ticket failed later, the page says that the money did not
  reach the card and that the organizer has to pay the guest back another way.

Refunds made before schema 45 have no row. Their tickets show as refunded without a
date. A ticket that was refunded after its event had closed shows as paid until someone
asks for a refund and Stripe answers that it was made.

## Asking for a refund

1. The API stores the request, writes `ticket.refund_requested` to the audit log with
   who asked, and commits. A ticket has at most one open request.
2. It asks Stripe under an idempotency key made from the stored request. Two clicks,
   two people, or a retry after a timeout repeat the same request and get one refund.
3. It reads the payment's refunds from Stripe and stores what they say. The same
   happens when a notice arrives.

If the API cannot tell whether the refund was made, the route answers 502 and the page
offers **Finish the refund**. That repeats the request, so it sends the money if Stripe
had not, and the page says so before it does. Stripe forgets idempotency keys after a
while. By then it refuses a second refund of the same payment, and the API recognizes
the first one by the request ID in its metadata.

While Stripe holds a refund the page offers **Check with Stripe**, which only reads.

Stripe refuses a refund when the payment is disputed, was already refunded, or belongs
to an account that is no longer connected. The page shows the reason and
lets you ask again. Once a refund did not reach the guest's card, Stripe accepts no other
for that payment, so the page says to
[pay the guest back another way](#paying-a-guest-back-outside-stripe).

## Paying a guest back outside Stripe

When a refund failed for good, the organizer pays the guest back outside Stripe and then
presses **I paid this guest back** (#231). The page names the guest and the amount, says
that it sends no money, and asks for confirmation. It cannot be undone.

- The ticket becomes `refunded`: the door refuses it and its place is on sale again.
- `ticket_refunds` gets a row with the status `paid_back`, and the audit log records
  `ticket.paid_back_outside` with who did it. Neither says that Stripe refunded the payment.
- The guest's ticket page says that the organizer says they paid them back, but not to
  their card, and to contact the organizer if they do not have the money.
- The report, settlement and money summary leave the ticket out, as they do any refunded
  ticket. The payment itself is still in the Stripe account, so Stripe shows that much more
  than the report.
- The failed refund leaves the event's payment problems.

The page offers this only before the event closes, because the report counts tickets then.
It does not offer it after a dispute, because the guest's bank may already have returned
the money. A ticket that was cancelled before its refund failed can be marked too, so that
its guest no longer reads that the money is missing.

## Refunding everyone

When the show is [cancelled](event-lifecycle-changes.md#cancelling-the-show) the page also
offers **Refund everyone**, with the total and the number of tickets to confirm. Cancelling
does not refund anybody by itself.

The page asks for one refund after another through the route below, so each ticket keeps its
own result. It goes on when Stripe refuses one or does not answer about it, and stops at any
other error. Starting again asks only for the tickets that can still be refunded. It cannot
pay a guest twice, for the reasons above. The page has to stay open until it is done.

A guest who was paying when the show was cancelled can still get a paid ticket a few minutes
later. The page says so for 15 minutes, also when nobody had paid yet.

## Cancelling a free ticket

A free ticket has nothing to refund. An owner or organizer can cancel one under **Free
tickets** on the event page, for example when somebody took several places to keep others
out.

- The place is free again at once, and the door refuses the ticket.
- The guest gets an email that says so. The ticket page says it too.
- The guest can take a new ticket while there are places, so this does not keep anybody
  out.
- It cannot be undone. The audit log names who did it (`ticket.cancelled`).
- A guest who is already checked in keeps their ticket. So does everybody once the show
  is cancelled or closed.

A guest who cannot come can give the ticket back under **Can't come?** on the ticket page (#291).
That does the same, with these differences:

- Anybody who has the link of the ticket can do it. So the guest gets an email that says it
  happened and how to get a new ticket.
- It ends when the show is over. The page stops offering it when the show starts.
- The audit log has `ticket.given_back` and no name.
- The ticket still counts towards the [ten that one address can get](request-limits.md).
  Otherwise somebody could take tickets and give them back again and again, and each time
  send two emails to somebody else's address.

## Who can refund

| Person | How |
| --- | --- |
| Owner and finance members of the workspace | The event page, or Stripe for an account they can sign in to |
| Organizer, crew, door and other members | They cannot, and do not see the list |
| The platform's owner | Stripe, for sales on the platform's account. For any other workspace, its owner first adds them as a finance member |

There is no platform-wide role. It would show one person every organizer's guests. An
organizer can add or remove a finance member at any time, and the audit log names who
asked for each refund.

## Routes

| Route | Who |
| --- | --- |
| `GET /api/events/{eventID}/paid-tickets` | owner, finance |
| `POST /api/events/{eventID}/paid-tickets/{ticketID}/refund` | owner, finance |
| `POST /api/events/{eventID}/paid-tickets/{ticketID}/paid-back` | owner, finance |
| `GET /api/events/{eventID}/free-tickets` | owner, organizer |
| `POST /api/events/{eventID}/free-tickets/{ticketID}/cancel` | owner, organizer |

Both webhook endpoints need `charge.refunded`, `refund.updated` and `refund.failed`.
Stripe sends `charge.refunded` even while it holds a refund, so the notice only prompts
the API to ask. Without the other two events a held refund that is paid out later
changes the ticket only when someone presses **Check with Stripe**.

A restricted `STRIPE_SECRET_KEY` needs write access to refunds.

Tests use a fake that behaves as the Stripe sandbox did on 2026-12-22. They never call
Stripe.
