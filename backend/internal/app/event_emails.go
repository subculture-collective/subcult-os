package app

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// This file emails the guests and crew of a show that it is cancelled, postponed or has
// moved, once its owner asks for it. notification_events holds who was told, so asking again reaches only
// new people. See docs/development/event-lifecycle-changes.md.

type eventEmailsDTO struct {
	Guests eventEmailDTO `json:"guests"`
	Crew   eventEmailDTO `json:"crew"`
}

// eventEmailDTO is the message to one group and what became of it.
type eventEmailDTO struct {
	Subject string `json:"subject"`
	Body    string `json:"body"`
	// ToSend counts the people who have not been emailed.
	ToSend  int `json:"toSend"`
	Waiting int `json:"waiting"`
	// Held messages are never sent: email was switched off when they were made.
	Held int `json:"held"`
	Sent int `json:"sent"`
	// Failed lists the addresses that the message may not have reached.
	Failed []string `json:"failed"`
}

// eventEmails is what to tell people about one change to a show.
type eventEmails struct {
	RelatedType, RelatedID, AuditAction, Subject string
	Guests, Crew                                 eventEmailGroup
}

type eventEmailGroup struct {
	Kind string
	// Preview is the message as its sender reads it, without anyone's own ticket links.
	Preview string
	Emails  []eventEmail
}

type eventEmail struct {
	To, Body string
}

// handleEventEmails shows the messages and what became of them. A POST first queues them
// for everyone who was not told yet. The times in them are in the zone of the event, or in the
// timeZone of the request for an event without one.
func (a *App) handleEventEmails(compose func(context.Context, pgx.Tx, eventRow, *time.Location) (eventEmails, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if a.db == nil {
			writeError(w, http.StatusInternalServerError, "database unavailable")
			return
		}
		zone, err := time.LoadLocation(r.URL.Query().Get("timeZone"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid timeZone")
			return
		}
		ctx := r.Context()
		var event *lockedEvent
		var out eventEmailsDTO
		if err := a.runOperatorCommand(r, permCloseEvents, func(tx pgx.Tx) (workspaceID string, err error) {
			if event, err = a.lockEvent(ctx, tx, r.PathValue("eventID")); err != nil {
				return "", err
			}
			return event.WorkspaceID, nil
		}, func(tx pgx.Tx, actorID string) error {
			emails, err := compose(ctx, tx, event.eventRow, showLocation(event.TimeZone, zone))
			if err != nil {
				return err
			}
			if r.Method == http.MethodPost {
				if err := a.queueEventEmails(ctx, tx, event.eventRow, actorID, emails); err != nil {
					return err
				}
			}
			out, err = eventEmailState(ctx, tx, event.ID, emails)
			return err
		}); err != nil {
			writeCommandError(w, err, "could not email guests and crew")
			return
		}
		writeJSON(w, http.StatusOK, out)
	}
}

// eventCrewSQL lists the people with an open shift and those who were accepted for a role,
// who count as crew before they are given one. It takes the event, its workspace,
// {assigned_crew} and null.
const eventCrewSQL = `
	select crew.email from (` + lifecycleNoticeRecipientsSQL + `) crew
	union
	select lower(btrim(applicant_email)) from event_role_applications where event_id = $1 and status in ('accepted', 'confirmed')`

// cancellationEmails tells everyone that a show is cancelled. Someone who is both a guest
// and crew gets both messages, because the one to crew says nothing about tickets.
func (a *App) cancellationEmails(ctx context.Context, tx pgx.Tx, event eventRow, zone *time.Location) (eventEmails, error) {
	if !event.CancelledAt.Valid {
		return eventEmails{}, refuse(http.StatusConflict, "event is not cancelled")
	}
	title := eventEmailTitle(event)
	cancelled := title + " on " + eventEmailTime(event.StartsAt, zone) + " is cancelled."
	toGuest := cancelled + " Tickets no longer get you in.\n"
	if event.PricingMode != "free" {
		toGuest += "\nIf you paid, the organizer handles your refund. Your ticket page shows whether the money has been sent back.\n"
	}
	toCrew := cancelled + " You were on its crew or had a role in it, and you are no longer needed for it."
	out := eventEmails{
		RelatedType: "event_cancellation", RelatedID: event.ID, AuditAction: "event.cancellation_emailed", Subject: "Cancelled: " + title,
		Guests: eventEmailGroup{Kind: "event.cancelled.guest"}, Crew: eventEmailGroup{Kind: "event.cancelled.crew"},
	}
	return a.emailEveryone(ctx, tx, event, out, toGuest, toCrew, "free", "paid", "refunded")
}

// postponementEmails tells everyone that a show is off its date and has no new one yet.
func (a *App) postponementEmails(ctx context.Context, tx pgx.Tx, event eventRow, zone *time.Location) (eventEmails, error) {
	if !lifecycleFromEventRow(event).IsPostponed() {
		return eventEmails{}, refuse(http.StatusConflict, "event is not postponed")
	}
	title := eventEmailTitle(event)
	postponed := title + " is postponed. It was planned for " + eventEmailTime(event.StartsAt, zone) + ", and there is no new date yet."
	toGuest := postponed + " Your ticket stays valid for the new date.\n"
	if event.PricingMode != "free" {
		toGuest += "\nIf you paid and do not want to wait, you can ask the organizer for a full refund.\n"
	}
	toCrew := postponed + " You are on its crew or have a role in it, and you are not needed on that date."
	out := eventEmails{
		RelatedType: "event_postponement", AuditAction: "event.postponement_emailed", Subject: "Postponed: " + title,
		Guests: eventEmailGroup{Kind: "event.postponed.guest"}, Crew: eventEmailGroup{Kind: "event.postponed.crew"},
	}
	if err := tx.QueryRow(ctx, `
		select id from event_moves where event_id = $1 and to_starts_at is null order by moved_at desc limit 1
	`, event.ID).Scan(&out.RelatedID); err != nil {
		return out, err
	}
	return a.emailEveryone(ctx, tx, event, out, toGuest, toCrew, "free", "paid")
}

// emailEveryone addresses one message to each guest whose ticket has one of the payment
// states, and one to each crew member.
func (a *App) emailEveryone(ctx context.Context, tx pgx.Tx, event eventRow, out eventEmails, toGuest, toCrew string, paymentStatuses ...string) (eventEmails, error) {
	out.Guests.Preview, out.Crew.Preview = toGuest+ticketLinkPreview, toCrew
	rows, err := tx.Query(ctx, `
		select lower(btrim(email)), array_agg(code order by created_at, id)
		from tickets where event_id = $1 and payment_status = any($2)
		group by 1 order by 1
	`, event.ID, paymentStatuses)
	if err != nil {
		return out, err
	}
	if out.Guests.Emails, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (eventEmail, error) {
		var to string
		var codes []string
		err := row.Scan(&to, &codes)
		return eventEmail{to, toGuest + a.ticketLinks(codes)}, err
	}); err != nil {
		return out, err
	}
	rows, err = tx.Query(ctx, eventCrewSQL+` order by 1`, event.ID, event.WorkspaceID, []string{"assigned_crew"}, nil)
	if err != nil {
		return out, err
	}
	out.Crew.Emails, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (eventEmail, error) {
		var to string
		err := row.Scan(&to)
		return eventEmail{to, toCrew}, err
	})
	return out, err
}

// moveEmails tells everyone who knows another start of a show, or knows it as postponed,
// when it starts now.
func (a *App) moveEmails(ctx context.Context, tx pgx.Tx, event eventRow, zone *time.Location) (eventEmails, error) {
	if !lifecycleFromEventRow(event).IsPublished() {
		return eventEmails{}, refuse(http.StatusConflict, "event must be published first")
	}
	title := eventEmailTitle(event)
	moved := func(was string) string {
		return title + " " + was + ", and is now on " + eventEmailTime(event.StartsAt, zone) + "."
	}
	toGuest := func(was string) string {
		body := moved(was) + " Your ticket is still valid.\n"
		if event.PricingMode != "free" {
			body += "\nIf you paid and cannot come at the new time, you can ask the organizer for a full refund before the show starts.\n"
		}
		return body
	}
	toCrew := func(was string) string {
		return moved(was) + " You are on its crew or have a role in it. Check the times of your shifts, and tell the organizer if you cannot come at the new time."
	}
	out := eventEmails{
		RelatedType: "event_move", AuditAction: "event.move_emailed", Subject: "New date and time: " + title,
		Guests: eventEmailGroup{Kind: "event.moved.guest"}, Crew: eventEmailGroup{Kind: "event.moved.crew"},
	}
	err := tx.QueryRow(ctx, `
		select m.id from event_moves m
		where m.event_id = $1 and m.to_starts_at is not null and (m.from_starts_at <> m.to_starts_at or (
			select previous.to_starts_at is null from event_moves previous
			where previous.event_id = m.event_id and previous.moved_at < m.moved_at order by previous.moved_at desc limit 1
		))
		order by m.moved_at desc limit 1
	`, event.ID).Scan(&out.RelatedID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !event.StartsAt.After(a.currentTime())) {
		return out, nil
	}
	if err != nil {
		return out, err
	}

	// Someone knows the start from when they got their ticket, or from the last of these
	// emails. When crew joined is not recorded, so they count as here from the beginning.
	// Whoever had a ticket or a role when the show was postponed knows it as postponed: its
	// page said so, also if nobody was emailed.
	knownSQL := func(kind, peopleSQL string) string {
		return `
			select * from (
				select person.email, person.codes, ` + movedFromSQL("person.since") + ` known, exists (
					select 1 from event_moves m where m.event_id = e.id and m.to_starts_at is null and m.moved_at > person.since
				) postponed
				from (
					select everyone.email, everyone.codes, greatest(everyone.since, (
						select max(told.moved_at) from notification_events n join event_moves told on told.id = n.related_id
						where n.event_id = $1 and n.notification_type = '` + kind + `' and n.recipient_email = everyone.email
					)) since from (` + peopleSQL + `) everyone
				) person join events e on e.id = $1
			) people
			where known is not null or postponed order by email`
	}
	const wasPostponed, plannedForAny = "was postponed", "has moved. It was planned for [the date they know]"
	const postponedOrPlanned = "[was postponed, or was planned for the date they know]"
	collect := func(rows pgx.Rows, group *eventEmailGroup, body func(was string) string) error {
		var to string
		var codes []string
		var known *time.Time
		var postponed bool
		preview := ""
		_, err := pgx.ForEachRow(rows, []any{&to, &codes, &known, &postponed}, func() error {
			was := wasPostponed
			if !postponed {
				was = "has moved. It was planned for " + eventEmailTime(*known, zone)
			}
			group.Emails = append(group.Emails, eventEmail{to, body(was) + a.ticketLinks(codes)})
			switch {
			case preview == "" || preview == was:
				preview = was
			case postponed || preview == wasPostponed || preview == postponedOrPlanned:
				preview = postponedOrPlanned
			default:
				preview = plannedForAny
			}
			return nil
		})
		group.Preview = body(preview)
		return err
	}
	rows, err := tx.Query(ctx, knownSQL(out.Guests.Kind, `
		select lower(btrim(email)) email, array_agg(code order by created_at, id) codes, min(created_at) since
		from tickets where event_id = $1 and payment_status in ('free', 'paid') group by 1
	`), event.ID)
	if err != nil {
		return out, err
	}
	if err := collect(rows, &out.Guests, toGuest); err != nil {
		return out, err
	}
	out.Guests.Preview += ticketLinkPreview
	rows, err = tx.Query(ctx, knownSQL(out.Crew.Kind, `
		select email, '{}'::text[] codes, '-infinity'::timestamptz since from (`+eventCrewSQL+`) crew
	`), event.ID, event.WorkspaceID, []string{"assigned_crew"}, nil)
	if err != nil {
		return out, err
	}
	err = collect(rows, &out.Crew, toCrew)
	return out, err
}

func eventEmailTitle(event eventRow) string {
	return strings.Join(strings.Fields(event.Title), " ")
}

func eventEmailTime(at time.Time, zone *time.Location) string {
	return at.In(zone).Format("Monday 2 January 2006 at 15:04 MST")
}

const ticketLinkPreview = "\nView your ticket: [link to their ticket]"

func (a *App) ticketLinks(codes []string) string {
	links := ""
	for _, code := range codes {
		links += "\nView your ticket: " + a.publicTicketURL(code)
	}
	return links
}

func (a *App) queueEventEmails(ctx context.Context, tx pgx.Tx, event eventRow, actorID string, emails eventEmails) error {
	queued := 0
	for _, group := range []eventEmailGroup{emails.Guests, emails.Crew} {
		for _, email := range group.Emails {
			created, err := a.enqueueNotification(ctx, tx, enqueueNotificationParams{
				WorkspaceID: event.WorkspaceID, EventID: event.ID, RecipientEmail: email.To, NotificationType: group.Kind,
				RelatedType: emails.RelatedType, RelatedID: emails.RelatedID, IdempotencyKey: group.Kind + ":" + emails.RelatedID + ":" + email.To,
				Subject: emails.Subject, Body: email.Body, Preview: emails.Subject, CreatedByPersonID: actorID,
			})
			if err != nil {
				return err
			}
			if created {
				queued++
			}
		}
	}
	if queued == 0 {
		return nil
	}
	return auditTx(ctx, tx, actorID, emails.AuditAction, "event", event.ID, map[string]any{"workspaceId": event.WorkspaceID, "queued": queued})
}

func eventEmailState(ctx context.Context, tx pgx.Tx, eventID string, emails eventEmails) (eventEmailsDTO, error) {
	var out eventEmailsDTO
	for _, group := range []struct {
		emails eventEmailGroup
		dto    *eventEmailDTO
	}{{emails.Guests, &out.Guests}, {emails.Crew, &out.Crew}} {
		*group.dto = eventEmailDTO{Subject: emails.Subject, Body: group.emails.Preview, Failed: []string{}}
		rows, err := tx.Query(ctx, `
			select n.recipient_email, coalesce(o.delivery_status, ''), coalesce(o.feedback_rank, 0)
			from notification_events n left join email_outbox o on o.id = n.email_outbox_id
			where n.event_id = $1 and n.notification_type = $2 and n.related_id::text = $3 order by n.recipient_email
		`, eventID, group.emails.Kind, emails.RelatedID)
		if err != nil {
			return out, err
		}
		var to, status string
		var feedback int
		told := map[string]bool{}
		if _, err := pgx.ForEachRow(rows, []any{&to, &status, &feedback}, func() error {
			told[to] = true
			switch {
			case status == "held":
				group.dto.Held++
			case status == "pending" || status == "leased":
				group.dto.Waiting++
			// The provider can still report that it failed (2), was blocked (3) or bounced (4).
			case status == "accepted" && (feedback < 2 || feedback > 4):
				group.dto.Sent++
			default:
				group.dto.Failed = append(group.dto.Failed, to)
			}
			return nil
		}); err != nil {
			return out, err
		}
		for _, email := range group.emails.Emails {
			if !told[email.To] {
				group.dto.ToSend++
			}
		}
	}
	return out, nil
}
