# Public money summary

An owner or finance member can publish where a closed show's money went (#120).
It is off by default. Nothing is public until someone previews the summary and
publishes it, and withdrawing it removes it from the next public read. A
[cancelled show](event-lifecycle-changes.md#cancelling-the-show) cannot have one, because
its guests are still getting their money back.

## What the public sees

`GET /api/public/events/{slug}/money-summary` returns the show's title, start time
and address, with totals for each category and currency, what happened to the money
left over, and when the summary was published. The web client shows it at the
event's usual address, which otherwise says that a closed show is unavailable. The
page asks search engines not to list it.

Categories come from a fixed list in `event_money_summary.go`. The organizer picks
one for each amount and cannot type a label, so a payee's name cannot reach the
summary. A category that holds one payment still shows what that person or business
was paid; the panel warns about this for performers and crew.

## Where the figures come from

- Paid ticket sales, from the finalized settlement, less what guests have back through
  Stripe. That includes refunds after closing, which leave the settlement as it is.
- Every settlement adjustment. A negative one counts as money out.
- Current recorded payments, in and out. A corrected payment counts once.

Budgets and bills are plans, so they are left out. The panel tells the organizer
how much of the recorded bills is unpaid. Currencies are never converted or added
together.

## Out-of-date summaries

Publishing stores the totals and a SHA-256 of the settlement ID and the amounts
behind them. When an amount changes later, the stored totals stay as published and
the public page says that they may be out of date, until the organizer updates or
withdraws the summary. A refund is such a change. Renaming a payment is not. Publishing
is refused if an amount changed after the preview.

## Private routes

All need the workspace `finance` permission and a finalized settlement, except that
a published summary can always be withdrawn.

| Route | Use |
| --- | --- |
| `GET /api/events/{eventID}/money-summary` | The amounts, their categories and the published summary |
| `POST /api/events/{eventID}/money-summary/preview` | Exactly what publishing would show; saves nothing |
| `PUT /api/events/{eventID}/money-summary` | Publish or update |
| `DELETE /api/events/{eventID}/money-summary` | Withdraw |

Publishing and withdrawing write `event.money_summary_published` and
`event.money_summary_withdrawn` to the audit log. The summary is not written to AT
Protocol records. Showing what a named person was paid would need their consent
and is not supported.
