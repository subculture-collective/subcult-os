package app

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// staffingState is a shift or task as the people on it know it.
type staffingState struct {
	WorkspaceID string
	EventID     string
	EventTitle  string
	TimeZone    sql.NullString
	ItemID      string
	Title       string
	Status      string
	StartsAt    sql.NullTime
	EndsAt      sql.NullTime
	// Holders are the addresses of the single assignee (a current member, or an accepted
	// application) and of every current member with an active claim.
	Holders []string
	// ReadAt is the time of the transaction that read this.
	ReadAt time.Time
}

func loadStaffingState(ctx context.Context, tx pgx.Tx, itemID string) (staffingState, error) {
	var s staffingState
	err := tx.QueryRow(ctx, `
		select e.workspace_id, e.id, e.title, e.time_zone, esi.id, esi.title, esi.status, esi.starts_at, esi.ends_at, now(), array(
			select lower(btrim(p.email))
			from workspace_members wm
			join people p on p.id = wm.person_id
			where wm.workspace_id = e.workspace_id
			  and wm.removed_at is null
			  and wm.revoked_at is null
			  and (wm.expires_at is null or wm.expires_at > now())
			  and (wm.person_id = esi.assigned_person_id or exists (
				select 1 from event_staffing_claims c
				where c.staffing_item_id = esi.id and c.person_id = wm.person_id and c.status = 'active'
			  ))
			union
			select lower(btrim(era.applicant_email))
			from event_role_applications era
			where era.id = esi.assigned_application_id
			  and era.event_id = e.id
			  and era.status in ('accepted', 'confirmed')
			order by 1
		)
		from event_staffing_items esi
		join events e on e.id = esi.event_id
		where esi.id = $1
	`, itemID).Scan(&s.WorkspaceID, &s.EventID, &s.EventTitle, &s.TimeZone, &s.ItemID, &s.Title, &s.Status, &s.StartsAt, &s.EndsAt, &s.ReadAt, &s.Holders)
	return s, err
}

// planned says when the item is, in the time zone of its show: "planned for …". It is empty for an
// item without a time.
func (s staffingState) planned() string {
	zone := showLocation(s.TimeZone, time.UTC)
	switch {
	case s.StartsAt.Valid && s.EndsAt.Valid:
		end := eventEmailTime(s.EndsAt.Time, zone)
		// On the same day the clock time is enough, unless the clocks change in between.
		if day := "2006-01-02 MST"; s.StartsAt.Time.In(zone).Format(day) == s.EndsAt.Time.In(zone).Format(day) {
			end = s.EndsAt.Time.In(zone).Format("15:04 MST")
		}
		return "planned for " + eventEmailTime(s.StartsAt.Time, zone) + " to " + end
	case s.StartsAt.Valid:
		return "planned for " + eventEmailTime(s.StartsAt.Time, zone)
	case s.EndsAt.Valid:
		return "planned to end on " + eventEmailTime(s.EndsAt.Time, zone)
	}
	return ""
}

// emailStaffingChange tells the people who got a place since before was read, those who lost theirs,
// and those who kept it while the item moved to another time. Nobody is told about a shift that has
// started or is completed. The caller holds the locks on the event and the item from before that
// reading until the commit.
func (a *App) emailStaffingChange(ctx context.Context, tx pgx.Tx, before staffingState, actorID string) error {
	after, err := loadStaffingState(ctx, tx, before.ItemID)
	if err != nil {
		return err
	}
	if before.Status == "cancelled" {
		before.Holders = nil
	}
	expected := after.Holders
	if after.Status == "cancelled" {
		expected = nil
	}
	send := func(to, kind, subject, preview, body string) error {
		_, err := a.enqueueNotification(ctx, tx, enqueueNotificationParams{
			WorkspaceID: after.WorkspaceID, EventID: after.EventID, RecipientEmail: to, NotificationType: kind,
			RelatedType: "event_staffing_item", RelatedID: after.ItemID,
			// The same person can get and lose the same place more than once.
			IdempotencyKey: kind + ":" + after.ItemID + ":" + after.ReadAt.UTC().Format(time.RFC3339Nano) + ":" + to,
			Subject:        subject, Body: body, Preview: preview, CreatedByPersonID: actorID,
		})
		return err
	}
	toCome := func(s staffingState) bool {
		return !s.StartsAt.Valid || a.currentTime().Before(s.StartsAt.Time)
	}

	if toCome(before) && staffingStatusAccepting(before.Status) && after.Status != "completed" {
		title, show := emailWords(before.Title), emailWords(before.EventTitle)
		kind, subject := "staffing.unassigned", fmt.Sprintf("%s: you are no longer assigned to %s", show, title)
		body, is := fmt.Sprintf("You are no longer assigned to %s at %s.", title, show), "is"
		if after.Status == "cancelled" {
			kind, subject = "staffing.cancelled", fmt.Sprintf("%s: %s is cancelled", show, title)
			body, is = fmt.Sprintf("%s at %s is cancelled. You are no longer needed for it.", title, show), "was"
		}
		if planned := before.planned(); planned != "" {
			body += fmt.Sprintf(" It %s %s.", is, planned)
		}
		for _, to := range before.Holders {
			if slices.Contains(expected, to) {
				continue
			}
			if err := send(to, kind, subject, subject, body); err != nil {
				return err
			}
		}
	}
	if toCome(after) && staffingStatusAccepting(after.Status) {
		title, show := emailWords(after.Title), emailWords(after.EventTitle)
		was, is := before.planned(), after.planned()
		assigned := fmt.Sprintf("You have been assigned to %s at %s.", title, show)
		moved := fmt.Sprintf("%s at %s no longer has a set time.", title, show)
		if is != "" {
			assigned += fmt.Sprintf(" It is %s.", is)
			moved = fmt.Sprintf("%s at %s is now %s.", title, show, is)
		}
		if was != "" {
			moved += fmt.Sprintf(" It was %s.", was)
		}
		if is != "" {
			moved += " If you cannot make the new time, tell the organizers."
		}
		for _, to := range expected {
			kind, subject, preview, body := "staffing.assignment", fmt.Sprintf("%s: staffing assignment for %s", show, title), "Assignment for "+title, assigned
			if slices.Contains(before.Holders, to) {
				if was == is {
					continue
				}
				subject = fmt.Sprintf("%s: new time for %s", show, title)
				kind, preview, body = "staffing.moved", subject, moved
			}
			if err := send(to, kind, subject, preview, body); err != nil {
				return err
			}
		}
	}
	return nil
}
