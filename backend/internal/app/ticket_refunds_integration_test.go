package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stripe/stripe-go/v85"
)

// refundLedger makes and lists refunds the way Stripe's sandbox did when it was asked.
type refundLedger struct {
	paymentProvider
	mu sync.Mutex
	// refunds are listed by checkout, newest first.
	refunds  map[string][]paymentRefund
	requests map[string]refundRequest
	// next is what becomes of the next refund. It succeeds when next is empty.
	next    paymentRefund
	refusal refundRefusal
	// The provider fails before it makes the refund.
	down bool
	// The provider makes the refund but its answer is lost.
	lostReply bool
	// The provider does not list refunds.
	unlisted bool
}

func (l *refundLedger) RefundCheckout(_ context.Context, req refundRequest) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.down {
		return errors.New("outage")
	}
	if earlier, repeated := l.requests[req.RefundID]; repeated {
		if earlier != req {
			return fmt.Errorf("repeated request differs: %+v and %+v", earlier, req)
		}
		return nil
	}
	if l.refusal != "" {
		return l.refusal
	}
	var returned int64
	for _, refund := range l.refunds[req.SessionID] {
		if refund.Status != refundFailed {
			returned += refund.AmountCents
		} else if refund.Reason != refundCancelled {
			return refundRefusal(refundRefused)
		}
	}
	if returned >= int64(req.AmountCents) {
		return refundRefusal(refundAlreadyMade)
	}
	if returned > 0 {
		return refundRefusal(refundPartlyMade)
	}
	if l.requests == nil {
		l.requests = map[string]refundRequest{}
	}
	l.requests[req.RefundID] = req
	refund := l.next
	if refund.Status == "" {
		refund.Status = refundSucceeded
	}
	refund.ID, refund.RequestID, refund.AmountCents = "re_"+req.RefundID, req.RefundID, int64(req.AmountCents)
	l.add(req.SessionID, refund)
	if l.lostReply {
		return errors.New("reply lost")
	}
	return nil
}

func (l *refundLedger) add(sessionID string, refund paymentRefund) {
	if l.refunds == nil {
		l.refunds = map[string][]paymentRefund{}
	}
	l.refunds[sessionID] = append([]paymentRefund{refund}, l.refunds[sessionID]...)
}

func (l *refundLedger) CheckoutRefunds(_ context.Context, _, sessionID string) ([]paymentRefund, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.unlisted {
		return nil, errors.New("outage")
	}
	return slices.Clone(l.refunds[sessionID]), nil
}

// answers says whether the provider's answers reach the app.
func (r refundFixture) answers(arrive bool) {
	r.provider.lostReply, r.provider.unlisted = !arrive, !arrive
}

// settle changes what became of the newest refund.
func (r refundFixture) settle(status refundStatus, reason string) {
	r.provider.refunds[r.sessionID][0].Status, r.provider.refunds[r.sessionID][0].Reason = status, reason
}

func (r refundFixture) tickets(cookie *http.Cookie) []paidTicketDTO {
	r.t.Helper()
	var tickets []paidTicketDTO
	if err := json.Unmarshal([]byte(getJSON(r.t, r.app, cookie, "/api/events/"+r.eventID+"/paid-tickets", http.StatusOK).Body), &tickets); err != nil {
		r.t.Fatal(err)
	}
	return tickets
}

// cannotRefund checks that a refund is neither offered nor asked for.
func (r refundFixture) cannotRefund(message string) {
	r.t.Helper()
	asked := len(r.provider.requests)
	if reply := r.refund(r.ownerCookie, http.StatusConflict); r.tickets(r.ownerCookie)[0].CanRefund || !strings.Contains(reply.Body, message) || len(r.provider.requests) != asked {
		r.t.Fatalf("a refund is still possible: %s", reply.Body)
	}
}

// expect checks the ticket, what the event page says about its refund as
// "status reason", and how many refunds Stripe made.
func (r refundFixture) expect(paymentStatus, refund string, made int) {
	r.t.Helper()
	tickets := r.tickets(r.ownerCookie)
	if len(tickets) != 1 || tickets[0].ID != r.ticketID {
		r.t.Fatalf("paid tickets = %+v", tickets)
	}
	got := ""
	if summary := tickets[0].Refund; summary != nil {
		got = summary.Status
		if summary.Reason != nil {
			got += " " + *summary.Reason
		}
	}
	if tickets[0].PaymentStatus != paymentStatus || r.paymentStatus() != paymentStatus || got != refund || len(r.provider.refunds[r.sessionID]) != made {
		r.t.Fatalf("ticket is %s with refund %q and %d refunds at Stripe, want %s, %q and %d", tickets[0].PaymentStatus, got, len(r.provider.refunds[r.sessionID]), paymentStatus, refund, made)
	}
}

func (r refundFixture) refund(cookie *http.Cookie, want int) testResponse {
	r.t.Helper()
	return postJSON(r.t, r.app, cookie, "/api/events/"+r.eventID+"/paid-tickets/"+r.ticketID+"/refund", map[string]any{}, want)
}

func (r refundFixture) markPaidBack(cookie *http.Cookie, want int) testResponse {
	r.t.Helper()
	return postJSON(r.t, r.app, cookie, "/api/events/"+r.eventID+"/paid-tickets/"+r.ticketID+"/paid-back", map[string]any{}, want)
}

// failsForGood makes a refund that Stripe reports as failed, after which it refuses others.
func (r refundFixture) failsForGood(reason string) {
	r.t.Helper()
	r.provider.add(r.sessionID, paymentRefund{ID: "re_dashboard", Status: refundFailed, Reason: reason, AmountCents: 1500})
	r.send(r.notice(stripe.EventTypeRefundFailed, r.paymentID))
}

// guestReads returns what the guest's ticket page is told about the money.
func (r refundFixture) guestReads() string {
	r.t.Helper()
	ticket := mustObject(r.t, getJSON(r.t, r.app, nil, "/api/tickets/"+r.code, http.StatusOK).JSON)
	return fmt.Sprintf("%v failed=%v outside=%v", ticket["paymentStatus"], ticket["refundFailed"], ticket["paidBackOutside"])
}

// audits returns who is named in each of the ticket's audit entries for an action.
func (r refundFixture) audits(action string) []string {
	r.t.Helper()
	rows, err := r.app.db.Query(r.t.Context(), `
		select coalesce(p.email, '') from audit_entries a left join people p on p.id = a.actor_person_id
		where a.action = $1 and a.subject_id = $2 order by a.created_at
	`, action, r.ticketID)
	if err != nil {
		r.t.Fatal(err)
	}
	defer rows.Close()
	var actors []string
	for rows.Next() {
		var actor string
		if err := rows.Scan(&actor); err != nil {
			r.t.Fatal(err)
		}
		actors = append(actors, actor)
	}
	return actors
}

func TestTicketIsRefundedFromTheEventPage(t *testing.T) {
	r := newRefundFixture(t)
	r.expect("paid", "", 0)
	if ticket := r.tickets(r.ownerCookie)[0]; ticket.Email != r.email("buyer") || ticket.DisplayName == nil || *ticket.DisplayName != "Refund Guest" || ticket.AmountCents != 1500 || !ticket.CanRefund {
		t.Fatalf("paid ticket = %+v", ticket)
	}

	reply := mustObject(t, r.refund(r.ownerCookie, http.StatusOK).JSON)
	if reply["paymentStatus"] != "refunded" || mustObject(t, reply["refund"])["status"] != "succeeded" {
		t.Fatalf("reply = %v", reply)
	}
	r.expect("refunded", "succeeded", 1)
	if r.remaining() != 1 || r.doorFinds() != 0 {
		t.Fatalf("after the refund: remaining=%d door=%d", r.remaining(), r.doorFinds())
	}
	if asked, made := r.audits("ticket.refund_requested"), r.audits("ticket.payment_refunded"); !slices.Equal(asked, []string{r.email("owner")}) || len(made) != 1 {
		t.Fatalf("audit: asked by %v, made %v", asked, made)
	}

	// Stripe's own notice about it brings nothing new.
	notice := r.notice(stripe.EventTypeChargeRefunded, r.paymentID)
	r.send(notice)
	if outcome, reason := r.outcome(notice); outcome != "ignored" || reason != "duplicate_refund" {
		t.Fatalf("notice outcome = %s %s", outcome, reason)
	}
	r.cannotRefund("already refunded")
	r.expect("refunded", "succeeded", 1)
}

func TestOnlyPeopleWhoHandleMoneySeeAndRefundPaidTickets(t *testing.T) {
	r := newRefundFixture(t)
	_, memberID := memberIdentity(t, r.lifecycleFixture)
	list := "/api/events/" + r.eventID + "/paid-tickets"
	for _, role := range []string{roleOrganizer, roleDoor, roleCrew, roleMember, roleParticipant} {
		if _, err := r.app.db.Exec(t.Context(), `update workspace_members set role = $2 where id = $1`, memberID, role); err != nil {
			t.Fatal(err)
		}
		getJSON(t, r.app, r.memberCookie, list, http.StatusForbidden)
		r.refund(r.memberCookie, http.StatusForbidden)
		r.markPaidBack(r.memberCookie, http.StatusForbidden)
	}
	// Owning another workspace, or running the platform, gives no access here. The
	// platform's owner refunds in Stripe's Dashboard.
	outsider := newLifecycleFixture(t, r.app)
	getJSON(t, r.app, outsider.ownerCookie, list, http.StatusForbidden)
	r.refund(outsider.ownerCookie, http.StatusForbidden)
	getJSON(t, r.app, nil, list, http.StatusUnauthorized)
	r.refund(nil, http.StatusUnauthorized)
	r.expect("paid", "", 0)

	if _, err := r.app.db.Exec(t.Context(), `update workspace_members set role = 'finance' where id = $1`, memberID); err != nil {
		t.Fatal(err)
	}
	if tickets := r.tickets(r.memberCookie); len(tickets) != 1 {
		t.Fatalf("finance sees %+v", tickets)
	}
	r.refund(r.memberCookie, http.StatusOK)
	r.expect("refunded", "succeeded", 1)
	if asked := r.audits("ticket.refund_requested"); !slices.Equal(asked, []string{r.email("member")}) {
		t.Fatalf("asked by %v", asked)
	}
}

func TestRepeatedRefundRequestsMakeOneRefund(t *testing.T) {
	r := newRefundFixture(t)
	r.answers(false)
	r.refund(r.ownerCookie, http.StatusBadGateway)
	r.expect("paid", "requested", 1) // Stripe made it, but we do not know yet.
	r.answers(true)

	var wait sync.WaitGroup
	for range 4 {
		wait.Go(func() {
			req := httptest.NewRequest(http.MethodPost, "/api/events/"+r.eventID+"/paid-tickets/"+r.ticketID+"/refund", strings.NewReader("{}"))
			req.Header.Set("Content-Type", "application/json")
			req.AddCookie(r.ownerCookie)
			reply := httptest.NewRecorder()
			r.app.Handler().ServeHTTP(reply, req)
			if reply.Code != http.StatusOK && reply.Code != http.StatusConflict {
				t.Errorf("repeated request = %d: %s", reply.Code, reply.Body)
			}
		})
	}
	wait.Wait()
	r.expect("refunded", "succeeded", 1)
	if made := r.audits("ticket.payment_refunded"); len(made) != 1 {
		t.Fatalf("refund audit entries = %d", len(made))
	}
}

func TestRefundIsFoundAfterStripeForgotTheRequest(t *testing.T) {
	r := newRefundFixture(t)
	r.answers(false)
	r.refund(r.ownerCookie, http.StatusBadGateway)
	r.answers(true)
	r.provider.requests = nil // Stripe keeps idempotency keys for a limited time.
	r.refund(r.ownerCookie, http.StatusOK)
	r.expect("refunded", "succeeded", 1)
	if failed := r.audits("ticket.refund_failed"); len(failed) != 0 {
		t.Fatalf("a refund that was made is recorded as failed: %v", failed)
	}
}

// Stripe repeats an error under the same key, too, so its list has the last word.
func TestRefundIsFoundWhenOnlyItsAnswerWasLost(t *testing.T) {
	r := newRefundFixture(t)
	r.provider.lostReply = true
	r.refund(r.ownerCookie, http.StatusOK)
	r.expect("refunded", "succeeded", 1)
}

func TestRefundThatNeverReachedStripeStaysOpen(t *testing.T) {
	r := newRefundFixture(t)
	r.provider.down = true
	r.refund(r.ownerCookie, http.StatusBadGateway)
	r.expect("paid", "requested", 0)
	r.provider.down = false
	r.refund(r.ownerCookie, http.StatusOK)
	r.expect("refunded", "succeeded", 1)
}

// "Already refunded" may be about an earlier try of ours, so it does not close the
// request while the refunds cannot be read.
func TestRefusalIsNotBelievedWhileRefundsCannotBeRead(t *testing.T) {
	r := newRefundFixture(t)
	r.answers(false)
	r.refund(r.ownerCookie, http.StatusBadGateway)
	r.provider.requests, r.provider.lostReply = nil, false
	r.refund(r.ownerCookie, http.StatusBadGateway)
	r.expect("paid", "requested", 1)
	if !r.tickets(r.ownerCookie)[0].CanRefund {
		t.Fatal("an unanswered refund cannot be asked for again")
	}
	r.answers(true)
	r.refund(r.ownerCookie, http.StatusOK)
	r.expect("refunded", "succeeded", 1)
}

func TestHeldRefundKeepsTheTicketUntilTheMoneyMoves(t *testing.T) {
	r := newRefundFixture(t)
	r.provider.next = paymentRefund{Status: refundHeld, Reason: refundLowBalance}
	r.refund(r.ownerCookie, http.StatusOK)
	r.expect("paid", "held low_balance", 1)

	// Stripe says charge.refunded for a refund that it holds, too.
	notice := r.notice(stripe.EventTypeChargeRefunded, r.paymentID)
	r.send(notice)
	r.expect("paid", "held low_balance", 1)
	if r.remaining() != 0 || r.doorFinds() != 1 {
		t.Fatalf("held refund: remaining=%d door=%d", r.remaining(), r.doorFinds())
	}

	// Asking again only checks on it.
	r.settle(refundHeld, refundProcessing)
	r.refund(r.ownerCookie, http.StatusOK)
	r.expect("paid", "held processing", 1)

	r.settle(refundSucceeded, "")
	settled := r.notice(stripe.EventTypeRefundUpdated, r.paymentID)
	r.send(settled)
	r.expect("refunded", "succeeded", 1)
	if outcome, _ := r.outcome(settled); outcome != "refunded" {
		t.Fatalf("settled outcome = %s", outcome)
	}
	if problems, body := paymentProblems(t, r.lifecycleFixture, r.eventID); len(problems) != 0 {
		t.Fatalf("problems = %s", body)
	}
}

func TestHeldRefundThatFailsLeavesTheTicket(t *testing.T) {
	r := newRefundFixture(t)
	// This one was made in Stripe's Dashboard, so no request of ours exists.
	r.provider.add(r.sessionID, paymentRefund{ID: "re_dashboard", Status: refundHeld, Reason: refundLowBalance, AmountCents: 1500})
	held := r.notice(stripe.EventTypeChargeRefunded, r.paymentID)
	r.send(held)
	r.expect("paid", "held low_balance", 1)
	if outcome, reason := r.outcome(held); outcome != "ignored" || reason != "refund_held" {
		t.Fatalf("held outcome = %s %s", outcome, reason)
	}

	r.settle(refundFailed, refundLowBalance)
	failed := r.notice(stripe.EventTypeRefundFailed, r.paymentID)
	r.send(failed)
	r.send(r.notice(stripe.EventTypeRefundUpdated, r.paymentID))
	r.expect("paid", "failed low_balance", 1)
	if problems, body := paymentProblems(t, r.lifecycleFixture, r.eventID); len(problems) != 1 || problems[0].ID != failed.ID || problems[0].Reason != "refund_failed" {
		t.Fatalf("problems = %s", body)
	}
	r.cannotRefund("Pay the guest back another way")
	r.expect("paid", "failed low_balance", 1)
}

func TestRefundThatADisputeStoppedIsNotPaidAnotherWay(t *testing.T) {
	r := newRefundFixture(t)
	r.provider.add(r.sessionID, paymentRefund{ID: "re_dashboard", Status: refundFailed, Reason: refundDisputed, AmountCents: 1500})
	r.send(r.notice(stripe.EventTypeRefundFailed, r.paymentID))
	r.expect("paid", "failed disputed", 1)
	r.cannotRefund("Respond to the dispute")
}

func TestGuestIsPaidBackOutsideStripe(t *testing.T) {
	r := newRefundFixture(t)
	r.failsForGood(refundLowBalance)
	r.expect("paid", "failed low_balance", 1)
	if ticket := r.tickets(r.ownerCookie)[0]; !ticket.CanMarkPaidBack || r.remaining() != 0 || r.doorFinds() != 1 {
		t.Fatalf("before: %+v, remaining=%d door=%d", ticket, r.remaining(), r.doorFinds())
	}

	r.markPaidBack(r.ownerCookie, http.StatusOK)
	r.expect("refunded", "paid_back", 1)
	if ticket := r.tickets(r.ownerCookie)[0]; ticket.CanMarkPaidBack || ticket.Refund.AmountCents != 1500 || r.remaining() != 1 || r.doorFinds() != 0 {
		t.Fatalf("after: %+v, remaining=%d door=%d", ticket, r.remaining(), r.doorFinds())
	}
	if got := r.guestReads(); got != "refunded failed=false outside=true" {
		t.Fatalf("the guest reads %s", got)
	}
	if problems, body := paymentProblems(t, r.lifecycleFixture, r.eventID); len(problems) != 0 {
		t.Fatalf("the failed refund still needs attention: %s", body)
	}

	// Neither a second click nor a late notice from Stripe changes anything.
	r.markPaidBack(r.ownerCookie, http.StatusOK)
	r.send(r.notice(stripe.EventTypeRefundUpdated, r.paymentID))
	r.cannotRefund("already paid back outside Stripe")
	r.expect("refunded", "paid_back", 1)
	if marked, made := r.audits("ticket.paid_back_outside"), r.audits("ticket.payment_refunded"); !slices.Equal(marked, []string{r.email("owner")}) || len(made) != 0 {
		t.Fatalf("audit: marked by %v, refunded at Stripe %v", marked, made)
	}

	postJSON(t, r.app, r.ownerCookie, "/api/events/"+r.eventID+"/end-of-night", map[string]any{}, http.StatusOK)
	settlement := mustObject(t, getJSON(t, r.app, r.ownerCookie, "/api/events/"+r.eventID+"/settlement", http.StatusOK).JSON)
	if settlement["grossPaidRevenueCents"] != float64(0) || settlement["paidTicketCount"] != float64(0) || settlement["reservedCount"] != float64(0) {
		t.Fatalf("the settlement counts the ticket as kept income: %v", settlement)
	}
	r.markPaidBack(r.ownerCookie, http.StatusOK)
}

// The ticket is cancelled already, but its guest still reads that the money is missing.
func TestGuestOfACancelledTicketIsPaidBackOutsideStripe(t *testing.T) {
	r := newRefundFixture(t)
	r.refund(r.ownerCookie, http.StatusOK)
	r.settle(refundFailed, refundCardUnavailable)
	r.send(r.notice(stripe.EventTypeRefundFailed, r.paymentID))
	if got := r.guestReads(); got != "refunded failed=true outside=false" {
		t.Fatalf("the guest reads %s", got)
	}
	r.markPaidBack(r.ownerCookie, http.StatusOK)
	r.expect("refunded", "paid_back", 1)
	if got := r.guestReads(); got != "refunded failed=false outside=true" {
		t.Fatalf("the guest reads %s", got)
	}
}

func TestOnlyARefundThatFailedForGoodIsPaidBackOutsideStripe(t *testing.T) {
	for name, tc := range map[string]struct {
		before        func(refundFixture)
		ticket, shown string
		made          int
	}{
		"never refunded": {func(refundFixture) {}, "paid", "", 0},
		"refunded":       {func(r refundFixture) { r.refund(r.ownerCookie, http.StatusOK) }, "refunded", "succeeded", 1},
		"held": {func(r refundFixture) {
			r.provider.next = paymentRefund{Status: refundHeld, Reason: refundLowBalance}
			r.refund(r.ownerCookie, http.StatusOK)
		}, "paid", "held low_balance", 1},
		"not answered": {func(r refundFixture) {
			r.answers(false)
			r.refund(r.ownerCookie, http.StatusBadGateway)
		}, "paid", "requested", 1},
		"cancelled in Stripe": {func(r refundFixture) { r.failsForGood(refundCancelled) }, "paid", "failed cancelled", 1},
		"disputed":            {func(r refundFixture) { r.failsForGood(refundDisputed) }, "paid", "failed disputed", 1},
		"refused": {func(r refundFixture) {
			r.provider.refusal = refundRefused
			r.refund(r.ownerCookie, http.StatusConflict)
		}, "paid", "failed refused", 0},
		"event closed": {func(r refundFixture) {
			r.failsForGood(refundLowBalance)
			postJSON(r.t, r.app, r.ownerCookie, "/api/events/"+r.eventID+"/end-of-night", map[string]any{}, http.StatusOK)
		}, "paid", "failed low_balance", 1},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRefundFixture(t)
			tc.before(r)
			if r.tickets(r.ownerCookie)[0].CanMarkPaidBack {
				t.Error("it is offered")
			}
			r.markPaidBack(r.ownerCookie, http.StatusConflict)
			r.expect(tc.ticket, tc.shown, tc.made)
			if marked := r.audits("ticket.paid_back_outside"); len(marked) != 0 {
				t.Errorf("marked by %v", marked)
			}
		})
	}
}

func TestPartialRefundsAddUp(t *testing.T) {
	r := newRefundFixture(t)
	step := func(shown string, amountCents int, outcome string) {
		t.Helper()
		notice := r.notice(stripe.EventTypeRefundUpdated, r.paymentID)
		r.send(notice)
		r.expect("paid", shown, len(r.provider.refunds[r.sessionID]))
		if ticket := r.tickets(r.ownerCookie)[0]; ticket.CanRefund || ticket.Refund.AmountCents != amountCents {
			t.Fatalf("ticket = %+v, refund %+v", ticket, ticket.Refund)
		}
		if got, reason := r.outcome(notice); got+" "+reason != outcome {
			t.Fatalf("outcome = %s %s, want %s", got, reason, outcome)
		}
	}
	r.provider.add(r.sessionID, paymentRefund{ID: "re_first", Status: refundHeld, Reason: refundProcessing, AmountCents: 500})
	step("held processing", 500, "ignored refund_held")
	r.settle(refundSucceeded, "")
	step("partly_refunded", 500, "anomalous partly_refunded")
	r.provider.add(r.sessionID, paymentRefund{ID: "re_second", Status: refundFailed, Reason: refundCancelled, AmountCents: 1000})
	step("partly_refunded", 500, "anomalous refund_failed")
	r.cannotRefund("Part of this payment")

	r.provider.add(r.sessionID, paymentRefund{ID: "re_third", Status: refundSucceeded, AmountCents: 1000})
	r.send(r.notice(stripe.EventTypeChargeRefunded, r.paymentID))
	r.expect("refunded", "succeeded", 3)
}

func TestRefundCancelledInStripeCanBeAskedForAgain(t *testing.T) {
	r := newRefundFixture(t)
	r.provider.next = paymentRefund{Status: refundHeld, Reason: refundProcessing}
	r.refund(r.ownerCookie, http.StatusOK)
	r.settle(refundFailed, refundCancelled)
	r.send(r.notice(stripe.EventTypeRefundUpdated, r.paymentID))
	r.expect("paid", "failed cancelled", 1)
	r.provider.next = paymentRefund{}
	r.refund(r.ownerCookie, http.StatusOK)
	r.expect("refunded", "succeeded", 2)
}

func TestRefundThatFailsAfterItSucceededIsShown(t *testing.T) {
	r := newRefundFixture(t)
	r.refund(r.ownerCookie, http.StatusOK)
	stale := slices.Clone(r.provider.refunds[r.sessionID])
	r.settle(refundFailed, refundCardUnavailable)
	r.send(r.notice(stripe.EventTypeRefundFailed, r.paymentID))
	// The place may be sold again, so the ticket does not come back.
	r.expect("refunded", "failed card_unavailable", 1)
	if problems, body := paymentProblems(t, r.lifecycleFixture, r.eventID); len(problems) != 1 || problems[0].Reason != "refund_failed" || problems[0].Ticket.PaymentStatus != "refunded" {
		t.Fatalf("problems = %s", body)
	}

	// An answer that Stripe gave before the failure arrives late.
	current := r.provider.refunds[r.sessionID]
	r.provider.refunds[r.sessionID] = stale
	r.send(r.notice(stripe.EventTypeRefundUpdated, r.paymentID))
	r.provider.refunds[r.sessionID] = current
	r.expect("refunded", "failed card_unavailable", 1)

	r.cannotRefund("Pay the guest back another way")
}

func TestRefusedRefundSaysWhy(t *testing.T) {
	for name, tc := range map[string]struct {
		prepare       func(r refundFixture)
		message       string
		ticket, shown string
	}{
		"disputed":     {func(r refundFixture) { r.provider.refusal = refundDisputed }, "disputed this payment", "paid", "failed disputed"},
		"account gone": {func(r refundFixture) { r.provider.refusal = refundAccountGone }, "no longer connected", "paid", "failed account_disconnected"},
		"refused":      {func(r refundFixture) { r.provider.refusal = refundRefused }, "Stripe refused", "paid", "failed refused"},
		"failed in Stripe a moment ago": {func(r refundFixture) {
			r.provider.add(r.sessionID, paymentRefund{ID: "re_dashboard", Status: refundFailed, Reason: refundCardUnavailable, AmountCents: 1500})
		}, "Stripe refused", "paid", "failed card_unavailable"},
		"refunded in Stripe a moment ago": {func(r refundFixture) {
			r.provider.add(r.sessionID, paymentRefund{ID: "re_dashboard", Status: refundSucceeded, AmountCents: 1500})
		}, "already refunded", "refunded", "succeeded"},
		"partly refunded in Stripe a moment ago": {func(r refundFixture) {
			r.provider.add(r.sessionID, paymentRefund{ID: "re_dashboard", Status: refundSucceeded, AmountCents: 500})
		}, "Part of this payment", "paid", "partly_refunded"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRefundFixture(t)
			tc.prepare(r)
			made := len(r.provider.refunds[r.sessionID])
			if reply := r.refund(r.ownerCookie, http.StatusConflict); !strings.Contains(reply.Body, tc.message) {
				t.Fatalf("reply = %s", reply.Body)
			}
			r.expect(tc.ticket, tc.shown, made)
			if again := r.tickets(r.ownerCookie)[0].CanRefund; again != (made == 0) {
				t.Fatalf("can be asked for again = %v", again)
			}
		})
	}
}

func TestRefundAfterCloseLeavesTheReportAlone(t *testing.T) {
	r := newRefundFixture(t)
	postJSON(t, r.app, r.ownerCookie, "/api/events/"+r.eventID+"/end-of-night", map[string]any{}, http.StatusOK)
	r.answers(false)
	r.refund(r.ownerCookie, http.StatusBadGateway)
	r.answers(true)
	r.send(r.notice(stripe.EventTypeChargeRefunded, r.paymentID)) // Knows more than we do.
	r.expect("paid", "succeeded", 1)
	r.refund(r.ownerCookie, http.StatusConflict)
	if problems, body := paymentProblems(t, r.lifecycleFixture, r.eventID); len(problems) != 0 {
		t.Fatalf("a refund made here is not a problem: %s", body)
	}
}

// The report counts tickets under the event's lock, so a refund waits for it.
func TestRefundWaitsWhileTheEventCloses(t *testing.T) {
	r := newRefundFixture(t)
	closing, err := r.app.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = closing.Rollback(context.Background()) }()
	var closingPID int
	if err := closing.QueryRow(t.Context(), `update events set status = 'end_of_night' where id = $1 returning pg_backend_pid()`, r.eventID).Scan(&closingPID); err != nil {
		t.Fatal(err)
	}
	r.inStripe(1500)
	notice, done := r.notice(stripe.EventTypeChargeRefunded, r.paymentID), make(chan error, 1)
	go func() { done <- r.app.processStripeWebhookEvent(t.Context(), notice) }()
	for waiting := false; !waiting; {
		select {
		case err := <-done:
			t.Fatalf("the refund did not wait: %v", err)
		case <-time.After(10 * time.Millisecond):
		}
		// Not in the closing transaction, which would keep the first list of connections it got.
		if err := r.app.db.QueryRow(t.Context(), `select exists (select 1 from pg_stat_activity where datname = current_database() and $1 = any(pg_blocking_pids(pid)))`, closingPID).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
	}
	if err := closing.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	r.expect("paid", "succeeded", 1)
}

func TestRefundNeedsAPaidTicketOfThisEvent(t *testing.T) {
	r := newRefundFixture(t)
	other := mustString(t, createEventWithPricing(t, r.lifecycleFixture, "Other Night", 5, "fixed", 1500, "usd"), "id")
	for path, want := range map[string]int{
		"/api/events/" + other + "/paid-tickets/" + r.ticketID + "/refund":            http.StatusNotFound,
		"/api/events/" + r.eventID + "/paid-tickets/" + uuid.NewString() + "/refund":  http.StatusNotFound,
		"/api/events/" + r.eventID + "/paid-tickets/nonsense/refund":                  http.StatusNotFound,
		"/api/events/" + uuid.NewString() + "/paid-tickets/" + r.ticketID + "/refund": http.StatusNotFound,
		"/api/events/nonsense/paid-tickets/" + r.ticketID + "/refund":                 http.StatusNotFound,
	} {
		postJSON(t, r.app, r.ownerCookie, path, map[string]any{}, want)
		postJSON(t, r.app, r.ownerCookie, strings.TrimSuffix(path, "refund")+"paid-back", map[string]any{}, want)
	}
	if _, err := r.app.db.Exec(t.Context(), `update tickets set payment_status = 'free' where id = $1`, r.ticketID); err != nil {
		t.Fatal(err)
	}
	r.refund(r.ownerCookie, http.StatusConflict)
	if len(r.tickets(r.ownerCookie)) != 0 || len(r.provider.refunds) != 0 {
		t.Fatalf("free ticket is listed or was refunded: %v", r.provider.refunds)
	}
}

// Organizers can edit a refund's metadata in their own Stripe account, so it must
// not reach another ticket's request.
func TestRefundMetadataCannotSettleAnotherTicketsRequest(t *testing.T) {
	r := newRefundFixture(t)
	r.answers(false)
	r.refund(r.ownerCookie, http.StatusBadGateway)
	r.answers(true)
	request := r.provider.refunds[r.sessionID][0].RequestID

	otherSession := testStripeSessionID(t, "cs_other")
	otherTicket, _ := insertPendingStripeTicket(t, r.lifecycleFixture, r.eventID, r.email("other"), "Other Guest", otherSession)
	if _, err := r.app.db.Exec(t.Context(), `update tickets set payment_status = 'paid', paid_at = now() where id = $1`, otherTicket); err != nil {
		t.Fatal(err)
	}
	otherPayment := testStripeID(t, "pi_other")
	r.provider.checkouts[otherPayment] = otherSession
	r.provider.add(otherSession, paymentRefund{ID: "re_forged", RequestID: request, Status: refundSucceeded, AmountCents: 1500})
	r.send(r.notice(stripe.EventTypeChargeRefunded, otherPayment))

	var mine, others string
	if err := r.app.db.QueryRow(t.Context(), `select (select status from ticket_refunds where id = $1), (select status from ticket_refunds where ticket_id = $2)`, request, otherTicket).Scan(&mine, &others); err != nil {
		t.Fatal(err)
	}
	if mine != "requested" || others != "succeeded" || r.paymentStatus() != "paid" {
		t.Fatalf("request is %s, the other refund %s and the ticket %s", mine, others, r.paymentStatus())
	}
}
