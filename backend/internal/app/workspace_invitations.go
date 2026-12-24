package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// An invitation lets the person who controls one email address join a workspace. Two
// things prove that control: the link in the invitation email, together with an account
// for the address, or a verified account for the address alone. The second finds its open
// invitations in GET /api/me, so nobody depends on the email.

// pendingInvitationDTO is an open invitation as the invited person sees it.
type pendingInvitationDTO struct {
	ID            string  `json:"id"`
	WorkspaceName string  `json:"workspaceName"`
	Role          string  `json:"role" enum:"crew,member,participant"`
	InvitedBy     *string `json:"invitedBy"`
}

// invitationLimit is how many people one person may invite. An invitation goes to an
// address that never asked for it.
var invitationLimit = publicLimit{"invitations", 60, time.Hour}

func (a *App) handleCreateInvitation(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	var req createInvitationRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	email := normalizeEmail(req.Email)
	if !strings.Contains(email, "@") {
		writeError(w, http.StatusBadRequest, "invalid email")
		return
	}
	role, ok := invitationRole(req.Role)
	if !ok {
		writeError(w, http.StatusBadRequest, "invitation role must be participant or crew")
		return
	}

	ctx := r.Context()
	workspaceID := r.PathValue("workspaceID")
	var invitation invitationCreatedDTO
	if err := a.runOperatorCommand(r, permManageMembers, inWorkspace(workspaceID), func(tx pgx.Tx, actorID string) error {
		joined, err := isWorkspaceMember(ctx, tx, workspaceID, email)
		if err != nil {
			return err
		}
		if joined {
			return refuse(http.StatusConflict, "This person is already on the member list. Change their access there.")
		}
		if invitation, err = a.inviteToWorkspace(ctx, tx, workspaceID, actorID, email, role); err != nil {
			return err
		}
		return a.sendInvitation(ctx, tx, invitation, actorID)
	}); err != nil {
		writeCommandError(w, err, "could not create invitation")
		return
	}
	writeJSON(w, http.StatusOK, invitation)
}

// isWorkspaceMember reports whether an account with this address is on the workspace's
// member list. Someone whose access was revoked or has expired still is, so an invitation
// does not undo that by accident.
func isWorkspaceMember(ctx context.Context, tx pgx.Tx, workspaceID, email string) (bool, error) {
	var joined bool
	err := tx.QueryRow(ctx, `
		select exists (
			select 1 from workspace_members m join people p on p.id = m.person_id
			where m.workspace_id = $1 and p.email = $2 and m.removed_at is null
		)
	`, workspaceID, email).Scan(&joined)
	return joined, err
}

// inviteToWorkspace records an invitation for someone who is not a member. It replaces the
// open one this address had, so that the newest decides which access it gives. The caller
// sends the link.
func (a *App) inviteToWorkspace(ctx context.Context, tx pgx.Tx, workspaceID, actorID, email, role string) (invitationCreatedDTO, error) {
	invitation := invitationCreatedDTO{WorkspaceID: workspaceID, Email: email, Role: role}
	if err := refuseIfBlocked(ctx, tx, workspaceID); err != nil {
		return invitation, err
	}
	if wait := a.public.take(invitationLimit, actorID); wait > 0 {
		return invitation, refuse(http.StatusTooManyRequests, fmt.Sprintf("too many invitations; try again in %.0f min", math.Ceil(wait.Minutes())))
	}
	token, hash, err := newToken()
	if err != nil {
		return invitation, err
	}
	invitation.Token = token
	if _, err := tx.Exec(ctx, `
		delete from workspace_invitations where workspace_id = $1 and email = $2 and accepted_at is null
	`, workspaceID, email); err != nil {
		return invitation, err
	}
	if err := tx.QueryRow(ctx, `
		insert into workspace_invitations (workspace_id, email, role, token_hash, invited_by_person_id)
		values ($1, $2, $3, $4, $5)
		returning id
	`, workspaceID, email, role, hash, actorID).Scan(&invitation.ID); err != nil {
		return invitation, err
	}
	return invitation, auditTx(ctx, tx, actorID, "workspace.invitation.created", "workspace_invitation", invitation.ID, map[string]any{
		"workspaceId": workspaceID,
		"email":       email,
		"role":        role,
	})
}

func (a *App) invitationURL(token string) string {
	return strings.TrimRight(a.config.PublicWebURL, "/") + "/invite/" + token
}

func (a *App) sendInvitation(ctx context.Context, tx pgx.Tx, invitation invitationCreatedDTO, actorID string) error {
	var workspace string
	var inviter sql.NullString
	if err := tx.QueryRow(ctx, `
		select w.name, p.display_name from workspaces w, people p where w.id = $1 and p.id = $2
	`, invitation.WorkspaceID, actorID).Scan(&workspace, &inviter); err != nil {
		return err
	}
	workspace = emailWords(workspace)
	invited := "You are invited to join " + workspace
	if name := emailWords(inviter.String); name != "" {
		invited = name + " invited you to join " + workspace
	}
	access := " as crew. You can see its events and your own shifts."
	if invitation.Role == roleParticipant {
		access = " as a participant. You can see your own shifts and pick up open ones."
	}
	_, err := a.enqueueEmailTx(ctx, tx, consentPurposeTransactional, outgoingEmail{
		Recipient: invitation.Email, Subject: "Join " + workspace + " on Subcult OS", RelatedType: "workspace_invitation", RelatedID: invitation.ID,
		Body: invited + " on Subcult OS" + access + "\n\nAccept the invitation:\n" + a.invitationURL(invitation.Token) +
			"\n\n" + signInWithInvitedAddress(invitation.Email) + "\n\nIf you did not expect this, you can ignore it.",
	})
	return err
}

func signInWithInvitedAddress(email string) string {
	return "Sign in or create an account with this address (" + email + "). The invitation works only for it."
}

// emailWords puts a name that someone typed on one line of an email, cut to a length that
// leaves no room for a message of its own.
func emailWords(text string) string {
	words := []rune(strings.Join(strings.Fields(text), " "))
	if len(words) > 80 {
		return string(words[:80]) + "…"
	}
	return string(words)
}

func (a *App) handleAcceptInvitation(w http.ResponseWriter, r *http.Request) {
	a.acceptInvitation(w, r, `i.token_hash = $1`, tokenHash(r.PathValue("token")))
}

// handleAcceptMyInvitation accepts an invitation listed in GET /api/me.
func (a *App) handleAcceptMyInvitation(w http.ResponseWriter, r *http.Request) {
	a.acceptInvitation(w, r, `i.id::text = $1`, r.PathValue("invitationID"))
}

// acceptInvitation makes the signed-in person a member with the access the invitation
// gives, also when they were a member before with other access. It answers with the
// workspace. Repeating it succeeds, because people reload the page of the link.
func (a *App) acceptInvitation(w http.ResponseWriter, r *http.Request, which, key string) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	personID, ok := a.requirePersonID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	ctx := r.Context()
	var workspace workspaceDTO
	if err := pgx.BeginFunc(ctx, a.db, func(tx pgx.Tx) error {
		var invitationID, email string
		var accepted, mine bool
		err := tx.QueryRow(ctx, `
			select i.id, i.workspace_id, w.name, i.role, i.email, i.accepted_at is not null, i.email = p.email
			from workspace_invitations i
			join workspaces w on w.id = i.workspace_id
			join people p on p.id = $2
			where `+which+`
			for update of i
		`, key, personID).Scan(&invitationID, &workspace.ID, &workspace.Name, &workspace.Role, &email, &accepted, &mine)
		if errors.Is(err, pgx.ErrNoRows) {
			return refuse(http.StatusNotFound, "This invitation is no longer open. A newer one may have replaced it.")
		}
		if err != nil {
			return err
		}
		if !mine && !accepted {
			return refuse(http.StatusForbidden, "This invitation is for another email address. Sign in with the address it was sent to.")
		}

		var role string
		var removed, active bool
		err = tx.QueryRow(ctx, `
			select role, removed_at is not null, revoked_at is null and (expires_at is null or expires_at > now())
			from workspace_members
			where workspace_id = $1 and person_id = $2
			for update
		`, workspace.ID, personID).Scan(&role, &removed, &active)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		joined := err == nil && !removed
		if mine && joined && active {
			workspace.Role = role
			return nil
		}
		if accepted {
			return refuse(http.StatusConflict, "This invitation has already been used.")
		}
		if joined {
			return refuse(http.StatusConflict, "Your access to this workspace has ended. Ask its owner about it.")
		}

		if _, err := tx.Exec(ctx, `
			insert into workspace_members (workspace_id, person_id, role)
			values ($1, $2, $3)
			on conflict (workspace_id, person_id) do update
			set role = excluded.role, removed_at = null, revoked_at = null, revoked_by_person_id = null, expires_at = null
		`, workspace.ID, personID, workspace.Role); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			update workspace_invitations set accepted_at = now()
			where workspace_id = $1 and email = $2 and accepted_at is null
		`, workspace.ID, email); err != nil {
			return err
		}
		// What they applied for before they had an account counts as theirs from now on.
		if _, err := tx.Exec(ctx, `
			update event_role_applications a set applicant_person_id = $2
			from events e
			where e.id = a.event_id and e.workspace_id = $1 and a.applicant_email = $3 and a.applicant_person_id is null
		`, workspace.ID, personID, email); err != nil {
			return err
		}
		return auditTx(ctx, tx, personID, "workspace.invitation.accepted", "workspace_invitation", invitationID, map[string]any{
			"workspaceId": workspace.ID,
			"email":       email,
			"role":        workspace.Role,
		})
	}); err != nil {
		writeCommandError(w, err, "could not accept invitation")
		return
	}
	writeJSON(w, http.StatusOK, workspace)
}

func (a *App) handleDeclineInvitation(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	personID, ok := a.requirePersonID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if err := pgx.BeginFunc(r.Context(), a.db, func(tx pgx.Tx) error {
		return closeInvitation(r.Context(), tx, personID, "workspace.invitation.declined",
			`email = (select email from people where id = $2)`, r.PathValue("invitationID"), personID)
	}); err != nil {
		writeCommandError(w, err, "could not decline invitation")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) handleCancelInvitation(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	workspaceID := r.PathValue("workspaceID")
	if err := a.runOperatorCommand(r, permManageMembers, inWorkspace(workspaceID), func(tx pgx.Tx, actorID string) error {
		return closeInvitation(r.Context(), tx, actorID, "workspace.invitation.cancelled",
			`workspace_id = $2`, r.PathValue("invitationID"), workspaceID)
	}); err != nil {
		writeCommandError(w, err, "could not cancel invitation")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// closeInvitation deletes an open invitation, which ends its link. The audit entry keeps
// who was invited. whose limits it to the ones the actor may close.
func closeInvitation(ctx context.Context, tx pgx.Tx, actorID, action, whose, invitationID, owner string) error {
	var workspaceID, email string
	err := tx.QueryRow(ctx, `
		delete from workspace_invitations
		where id::text = $1 and accepted_at is null and `+whose+`
		returning workspace_id, email
	`, invitationID, owner).Scan(&workspaceID, &email)
	if errors.Is(err, pgx.ErrNoRows) {
		return refuse(http.StatusNotFound, "This invitation is no longer open.")
	}
	if err != nil {
		return err
	}
	return auditTx(ctx, tx, actorID, action, "workspace_invitation", invitationID, map[string]any{"workspaceId": workspaceID, "email": email})
}

// loadPendingInvitations returns the invitations a person can accept: open ones for their
// address, in workspaces that do not list them as a member.
func (a *App) loadPendingInvitations(ctx context.Context, personID string) ([]pendingInvitationDTO, error) {
	rows, err := a.db.Query(ctx, `
		select i.id, w.name, i.role, inviter.display_name
		from people p
		join workspace_invitations i on i.email = p.email and i.accepted_at is null
		join workspaces w on w.id = i.workspace_id
		join people inviter on inviter.id = i.invited_by_person_id
		where p.id = $1
		  and not exists (
			select 1 from workspace_members m
			where m.workspace_id = i.workspace_id and m.person_id = p.id and m.removed_at is null
		  )
		order by i.created_at desc, i.id
	`, personID)
	if err != nil {
		return nil, err
	}
	invitations, err := pgx.CollectRows(rows, pgx.RowToStructByPos[pendingInvitationDTO])
	if invitations == nil {
		invitations = []pendingInvitationDTO{}
	}
	return invitations, err
}

func (a *App) listWorkspaceInvitations(ctx context.Context, workspaceID string) ([]invitationDTO, error) {
	rows, err := a.db.Query(ctx, `
		select id, email, role, accepted_at
		from workspace_invitations
		where workspace_id = $1
		order by created_at
	`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]invitationDTO, 0)
	for rows.Next() {
		var id, email, role string
		var acceptedAt sql.NullTime
		if err := rows.Scan(&id, &email, &role, &acceptedAt); err != nil {
			return nil, err
		}
		item := invitationDTO{ID: id, Email: email, Role: role}
		if acceptedAt.Valid {
			v := acceptedAt.Time.UTC().Format(time.RFC3339Nano)
			item.AcceptedAt = &v
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
