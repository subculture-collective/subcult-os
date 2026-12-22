package app

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
)

// This file emails people that a show is cancelled, once its owner asks for it.
// notification_events holds who was told, so asking again reaches only new people.
// See docs/development/event-lifecycle-changes.md.

const (
	cancellationToGuest = "event.cancelled.guest"
	cancellationToCrew  = "event.cancelled.crew"
)

type cancellationEmailDTO struct {
	Guests cancellationAudienceDTO `json:"guests"`
	Crew   cancellationAudienceDTO `json:"crew"`
}

// cancellationAudienceDTO is the message to one group and what became of it.
type cancellationAudienceDTO struct {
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

type cancellationEmail struct {
	To, Kind, Subject, Body string
}

// handleCancellationEmail shows the messages and what became of them. A POST first
// queues them for everyone who was not told yet.
func (a *App) handleCancellationEmail(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	ctx := r.Context()
	var event *lockedEvent
	var out cancellationEmailDTO
	if err := a.runOperatorCommand(r, permCloseEvents, func(tx pgx.Tx) (workspaceID string, err error) {
		if event, err = a.lockEvent(ctx, tx, r.PathValue("eventID")); err != nil {
			return "", err
		}
		return event.WorkspaceID, nil
	}, func(tx pgx.Tx, actorID string) error {
		if !event.CancelledAt.Valid {
			return refuse(http.StatusConflict, "event is not cancelled")
		}
		emails, err := a.cancellationEmails(ctx, tx, event.eventRow)
		if err != nil {
			return err
		}
		if r.Method == http.MethodPost {
			if err := a.queueCancellationEmails(ctx, tx, event.eventRow, actorID, emails); err != nil {
				return err
			}
		}
		out, err = cancellationEmailState(ctx, tx, event.eventRow, emails)
		return err
	}); err != nil {
		writeCommandError(w, err, "could not email about the cancellation")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// cancellationEmails lists everyone to tell. Someone who is both a guest and crew gets
// both messages, because the one to crew says nothing about tickets.
func (a *App) cancellationEmails(ctx context.Context, tx pgx.Tx, event eventRow) ([]cancellationEmail, error) {
	rows, err := tx.Query(ctx, `
		select lower(btrim(email)), array_agg(code order by created_at, id)
		from tickets where event_id = $1 and payment_status in ('free', 'paid', 'refunded')
		group by 1 order by 1
	`, event.ID)
	if err != nil {
		return nil, err
	}
	emails, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (cancellationEmail, error) {
		var to string
		var codes []string
		err := row.Scan(&to, &codes)
		for i, code := range codes {
			codes[i] = a.publicTicketURL(code)
		}
		return guestCancellationEmail(event, to, codes...), err
	})
	if err != nil {
		return nil, err
	}
	// People who were accepted for a role count as crew before they are given a shift.
	rows, err = tx.Query(ctx, `
		select crew.email from (`+lifecycleNoticeRecipientsSQL+`) crew
		union
		select lower(btrim(applicant_email)) from event_role_applications where event_id = $1 and status in ('accepted', 'confirmed')
		order by 1
	`, event.ID, event.WorkspaceID, []string{"assigned_crew"}, nil)
	if err != nil {
		return nil, err
	}
	crew, err := pgx.CollectRows(rows, pgx.RowTo[string])
	for _, to := range crew {
		emails = append(emails, crewCancellationEmail(event, to))
	}
	return emails, err
}

func guestCancellationEmail(event eventRow, to string, ticketURLs ...string) cancellationEmail {
	body := cancelledShowLine(event) + " Tickets no longer get you in.\n"
	if event.PricingMode != "free" {
		body += "\nIf you paid, the organizer handles your refund. Your ticket page shows whether the money has been sent back.\n"
	}
	for _, url := range ticketURLs {
		body += "\nView your ticket: " + url
	}
	return cancellationEmail{to, cancellationToGuest, cancellationSubject(event), body}
}

func crewCancellationEmail(event eventRow, to string) cancellationEmail {
	return cancellationEmail{to, cancellationToCrew, cancellationSubject(event),
		cancelledShowLine(event) + " You were on its crew or had a role in it, and you are no longer needed for it."}
}

func cancellationSubject(event eventRow) string {
	return "Cancelled: " + strings.Join(strings.Fields(event.Title), " ")
}

// cancelledShowLine names the date too, because a series can use one title for every show.
func cancelledShowLine(event eventRow) string {
	return fmt.Sprintf("%s on %s is cancelled.", strings.Join(strings.Fields(event.Title), " "), event.StartsAt.UTC().Format("2 January 2006, 15:04 UTC"))
}

func (a *App) queueCancellationEmails(ctx context.Context, tx pgx.Tx, event eventRow, actorID string, emails []cancellationEmail) error {
	queued := 0
	for _, email := range emails {
		created, err := a.enqueueNotification(ctx, tx, enqueueNotificationParams{
			WorkspaceID: event.WorkspaceID, EventID: event.ID, RecipientEmail: email.To, NotificationType: email.Kind,
			RelatedType: "event_cancellation", RelatedID: event.ID, IdempotencyKey: email.Kind + ":" + event.ID + ":" + email.To,
			Subject: email.Subject, Body: email.Body, Preview: email.Subject, CreatedByPersonID: actorID,
		})
		if err != nil {
			return err
		}
		if created {
			queued++
		}
	}
	if queued == 0 {
		return nil
	}
	return auditTx(ctx, tx, actorID, "event.cancellation_emailed", "event", event.ID, map[string]any{"workspaceId": event.WorkspaceID, "queued": queued})
}

func cancellationEmailState(ctx context.Context, tx pgx.Tx, event eventRow, emails []cancellationEmail) (cancellationEmailDTO, error) {
	guest, crew := guestCancellationEmail(event, "", "[link to their ticket]"), crewCancellationEmail(event, "")
	out := cancellationEmailDTO{
		Guests: cancellationAudienceDTO{Subject: guest.Subject, Body: guest.Body, Failed: []string{}},
		Crew:   cancellationAudienceDTO{Subject: crew.Subject, Body: crew.Body, Failed: []string{}},
	}
	audience := func(kind string) *cancellationAudienceDTO {
		if kind == cancellationToGuest {
			return &out.Guests
		}
		return &out.Crew
	}
	rows, err := tx.Query(ctx, `
		select n.notification_type, n.recipient_email, coalesce(o.delivery_status, ''), coalesce(o.feedback_rank, 0)
		from notification_events n left join email_outbox o on o.id = n.email_outbox_id
		where n.event_id = $1 and n.notification_type in ($2, $3) order by n.recipient_email
	`, event.ID, cancellationToGuest, cancellationToCrew)
	if err != nil {
		return out, err
	}
	var kind, to, status string
	var feedback int
	told := map[string]bool{}
	_, err = pgx.ForEachRow(rows, []any{&kind, &to, &status, &feedback}, func() error {
		told[kind+to] = true
		group := audience(kind)
		switch {
		case status == "held":
			group.Held++
		case status == "pending" || status == "leased":
			group.Waiting++
		// The provider can still report that it failed (2), was blocked (3) or bounced (4).
		case status == "accepted" && (feedback < 2 || feedback > 4):
			group.Sent++
		default:
			group.Failed = append(group.Failed, to)
		}
		return nil
	})
	for _, email := range emails {
		if !told[email.Kind+email.To] {
			audience(email.Kind).ToSend++
		}
	}
	return out, err
}
