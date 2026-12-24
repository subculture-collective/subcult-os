package app

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
)

// Workspace permission roles. "member" is kept as a permanent legacy alias
// for "crew" (see migrations/000010_workspace_authority.sql and
// docs/development/authority-model.md) so every existing row keeps working.
// New code should assign "crew" rather than "member".
const (
	roleOwner     = "owner"
	roleOrganizer = "organizer"
	roleFinance   = "finance"
	roleDoor      = "door"
	roleCrew      = "crew"
	roleMember    = "member" // legacy alias for roleCrew
	// roleParticipant is the tier below crew: a volunteer, performer or
	// vendor who works shifts but is not an operator. It carries
	// permParticipate and deliberately not permOperate, so every operator
	// route (which checks permOperate) refuses it.
	roleParticipant = "participant"
)

// assignableRoles are the roles a caller may set via the member-role-change
// endpoint. "member" is deliberately excluded: it is only read, never
// written, by new code.
var assignableRoles = map[string]bool{
	roleOwner:       true,
	roleOrganizer:   true,
	roleFinance:     true,
	roleDoor:        true,
	roleCrew:        true,
	roleParticipant: true,
}

func isAssignableRole(role string) bool {
	return assignableRoles[role]
}

// Workspace permissions. These are distinct from roles: a permission is a
// capability, a role is a named bundle of capabilities. See
// docs/development/authority-model.md for the full matrix and rationale.
const (
	permOperate     = "operate"     // baseline day-to-day operator access
	permParticipate = "participate" // own schedule, eligible open shifts and calendar only
	// plan and edit events and read the workspace's private coordination
	// data: contacts, applications, outreach activity, listings, archives,
	// templates, members and staffing notes. Crew, door and finance work an
	// event without it.
	permCoordinate          = "coordinate"
	permManageMembers       = "manage_members"       // change a member's role/expiry, revoke membership
	permManageDelegations   = "manage_delegations"   // create/revoke creator delegations
	permPublish             = "publish"              // authorize a public write on behalf of a profile
	permFinance             = "finance"              // settlement and financial operations
	permDoor                = "door"                 // door check-in operations
	permManageConsent       = "manage_consent"       // create/list/withdraw channel consent grants (CONSENT-01)
	permManageAnnouncements = "manage_announcements" // create/schedule/cancel/list announcements (SIGNAL-01)
	permManageImports       = "manage_imports"       // create review-only cultural import previews (IMPORT-01)
	// connect or revoke an external announcement channel binding (#221)
	permManageChannelBindings = "manage_channel_bindings"
	permCloseEvents           = "close_events"       // run end of night, or cancel or move a show
	permManageCommitments     = "manage_commitments" // create and change workspace commitments
	permConnectPayments       = "connect_payments"   // connect the organizer's own Stripe account
)

// rolePermissions is the least-privilege permission matrix. Every operator
// role includes permOperate, the baseline read/day-to-day access to the
// workspace's events and operations. roleParticipant is the one non-operator
// tier: it carries only permParticipate. Everything else is additive per role.
var rolePermissions = map[string]map[string]bool{
	roleOwner: {
		permOperate:               true,
		permCoordinate:            true,
		permManageMembers:         true,
		permManageDelegations:     true,
		permPublish:               true,
		permFinance:               true,
		permDoor:                  true,
		permManageConsent:         true,
		permManageAnnouncements:   true,
		permManageImports:         true,
		permManageChannelBindings: true,
		permCloseEvents:           true,
		permManageCommitments:     true,
		permConnectPayments:       true,
	},
	roleOrganizer: {
		permOperate:               true,
		permCoordinate:            true,
		permManageDelegations:     true,
		permPublish:               true,
		permManageConsent:         true,
		permManageAnnouncements:   true,
		permManageImports:         true,
		permManageChannelBindings: true,
	},
	roleFinance: {
		permOperate: true,
		permFinance: true,
	},
	roleDoor: {
		permOperate: true,
		permDoor:    true,
	},
	roleCrew: {
		permOperate: true,
	},
	roleMember: { // legacy alias for roleCrew
		permOperate: true,
	},
	roleParticipant: {
		permParticipate: true,
	},
}

func roleHasPermission(role, permission string) bool {
	perms, ok := rolePermissions[role]
	if !ok {
		return false
	}
	return perms[permission]
}

// Sentinel errors returned by authorize and authorizePublicWrite. Callers
// that only need an allow/deny decision can treat any non-nil error as
// deny; callers that need to distinguish the reason (for example to decide
// between a 403 and a 404) can use errors.Is.
var (
	// ErrMembershipDenied means the actor has no workspace membership, or
	// their membership has been removed, revoked, or has expired. Expired
	// and revoked memberships are treated as absent, not merely
	// unauthorized: they must not leak whether a role once existed.
	ErrMembershipDenied = errors.New("workspace membership is absent, revoked, or expired")
	// ErrPermissionDenied means the actor has an active membership, but
	// its role does not carry the requested permission.
	ErrPermissionDenied = errors.New("role does not carry the requested permission")
	// ErrDelegationDenied means the creator delegation required to
	// publish on behalf of a cultural profile is missing, expired, or
	// revoked.
	ErrDelegationDenied = errors.New("creator delegation is missing, expired, or revoked")
)

// activeMembership returns the caller's current workspace role, treating a
// removed, revoked, or expired membership identically to no membership at
// all. This is the single query every authority check in this package is
// built on: requireWorkspaceRole, authorize, and authorizePublicWrite all
// route through it so a revoked or expired actor is refused everywhere at
// once.
func (a *App) activeMembership(ctx context.Context, personID, workspaceID string) (string, error) {
	if a.db == nil {
		return "", ErrMembershipDenied
	}
	return activeMembershipWith(ctx, a.db, personID, workspaceID)
}

// activeMembershipWith runs the membership lookup on q. A handler that holds
// a transaction passes it here so the check reuses that connection instead of
// taking a second one from the pool. Expiry uses clock_timestamp() because
// now() inside that transaction is its start time, which can precede a lock
// wait.
func activeMembershipWith(ctx context.Context, q queryRower, personID, workspaceID string) (string, error) {
	if personID == "" || workspaceID == "" {
		return "", ErrMembershipDenied
	}
	var role string
	err := q.QueryRow(ctx, `
		select role
		from workspace_members
		where workspace_id = $1
		  and person_id = $2
		  and removed_at is null
		  and revoked_at is null
		  and (expires_at is null or expires_at > clock_timestamp())
	`, workspaceID, personID).Scan(&role)
	if err != nil {
		return "", ErrMembershipDenied
	}
	return role, nil
}

// authorize is the central permission check: it treats an absent, revoked,
// or expired membership as no membership, then checks the active role
// against the least-privilege permission matrix.
func (a *App) authorize(ctx context.Context, personID, workspaceID, permission string) error {
	if a.db == nil {
		return ErrMembershipDenied
	}
	return authorizeWith(ctx, a.db, personID, workspaceID, permission)
}

// authorizeWith is authorize on a caller-supplied connection or transaction.
func authorizeWith(ctx context.Context, q queryRower, personID, workspaceID, permission string) error {
	role, err := activeMembershipWith(ctx, q, personID, workspaceID)
	if err != nil {
		return err
	}
	if !roleHasPermission(role, permission) {
		return ErrPermissionDenied
	}
	return nil
}

// requireWorkspaceRole admits only the named roles, or any current member
// when none is named. It is built directly on activeMembership so a revoked
// or expired membership is refused exactly like an absent one. To admit every
// role that can do something, use requirePermission instead.
func (a *App) requireWorkspaceRole(r *http.Request, workspaceID string, allowed ...string) (personID string, role string, ok bool) {
	return a.requireWorkspaceRoleWith(r, a.db, workspaceID, allowed...)
}

// requireWorkspaceRoleWith is requireWorkspaceRole on a caller-supplied
// transaction. A handler that already holds one must use it: taking a second
// connection while holding the first lets a burst of requests exhaust the
// pool and wait on itself.
func (a *App) requireWorkspaceRoleWith(r *http.Request, q queryRower, workspaceID string, allowed ...string) (personID string, role string, ok bool) {
	personID, ok = a.requirePersonID(r)
	if !ok {
		return "", "", false
	}
	membershipRole, err := activeMembershipWith(r.Context(), q, personID, workspaceID)
	if err != nil {
		return "", "", false
	}
	if len(allowed) == 0 {
		return personID, membershipRole, true
	}
	for _, want := range allowed {
		if membershipRole == want {
			return personID, membershipRole, true
		}
	}
	return "", "", false
}

// requireCoordinator admits owners and organizers: the roles that plan
// events and may read the workspace's private coordination data. It returns
// the same values as requireWorkspaceRole.
func (a *App) requireCoordinator(r *http.Request, workspaceID string) (personID string, role string, ok bool) {
	return a.requireCoordinatorWith(r, a.db, workspaceID)
}

// requireCoordinatorWith is requireCoordinator on a caller-supplied
// transaction.
func (a *App) requireCoordinatorWith(r *http.Request, q queryRower, workspaceID string) (personID string, role string, ok bool) {
	return a.requireRoleWithPermission(r, q, workspaceID, permCoordinate)
}

// requireRoleWithPermission admits a current member whose role carries the
// permission, and returns that role for handlers that show or allow more to
// some roles than to others.
func (a *App) requireRoleWithPermission(r *http.Request, q queryRower, workspaceID, permission string) (personID string, role string, ok bool) {
	personID, role, ok = a.requireWorkspaceRoleWith(r, q, workspaceID)
	if !ok || !roleHasPermission(role, permission) {
		return "", "", false
	}
	return personID, role, true
}

// requirePermission is a permission-based sibling of requireWorkspaceRole
// for the new endpoints in this slice, which are defined in terms of
// capabilities (manage_members, manage_delegations) rather than role
// names.
func (a *App) requirePermission(r *http.Request, workspaceID, permission string) (personID string, ok bool) {
	return a.requirePermissionWith(r, a.db, workspaceID, permission)
}

// requirePermissionWith is requirePermission on a caller-supplied
// transaction.
func (a *App) requirePermissionWith(r *http.Request, q queryRower, workspaceID, permission string) (personID string, ok bool) {
	personID, ok = a.requirePersonID(r)
	if !ok {
		return "", false
	}
	if err := authorizeWith(r.Context(), q, personID, workspaceID, permission); err != nil {
		return "", false
	}
	return personID, true
}

// queryRower is the subset of pgx.Tx and pgxpool.Pool that
// isLastOwnerTx needs, so the last-owner guard can run either inside
// an in-flight transaction or directly against the pool.
type queryRower interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// isLastOwnerTx reports whether memberID is the only active (not removed, not
// revoked, not expired) owner of the workspace. Every last-owner guard in this
// package — blocking removal, demotion, and revocation of the sole owner —
// is built on it. An owner whose own access has ended is never the last one.
func isLastOwnerTx(ctx context.Context, q queryRower, workspaceID, memberID string) (bool, error) {
	var last bool
	err := q.QueryRow(ctx, `
		select coalesce(array_agg(id::text) = array[$2::text], false)
		from workspace_members
		where workspace_id = $1
		  and role = 'owner'
		  and removed_at is null
		  and revoked_at is null
		  and (expires_at is null or expires_at > now())
	`, workspaceID, memberID).Scan(&last)
	return last, err
}

// authorizePublicWrite is the publication authorization hook PUB-AUTH
// (#19) calls before a queued public write leaves the future publication
// outbox. It denies when the actor's workspace membership is revoked or
// expired, when their role lacks permPublish, or when the creator
// delegation for the target profile is missing, expired, or revoked.
// Every one of those is a deny, not merely a partial success: a queued
// write must never execute on a stale authorization decision.
func (a *App) authorizePublicWrite(ctx context.Context, actorPersonID, workspaceID, profileID string) error {
	if err := a.authorize(ctx, actorPersonID, workspaceID, permPublish); err != nil {
		return err
	}
	if a.db == nil || profileID == "" {
		return ErrDelegationDenied
	}
	var delegationID string
	err := a.db.QueryRow(ctx, `
		select id
		from creator_delegations
		where workspace_id = $1
		  and cultural_profile_id = $2
		  and revoked_at is null
		  and (expires_at is null or expires_at > now())
		order by granted_at desc
		limit 1
	`, workspaceID, profileID).Scan(&delegationID)
	if err != nil {
		return ErrDelegationDenied
	}
	return nil
}
