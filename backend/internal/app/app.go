package app

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	atprotocol "git.subcult.tv/PatrickFanella/subcult-os/internal/atproto"
	"github.com/jackc/pgx/v5/pgxpool"
)

type App struct {
	config         Config
	db             *pgxpool.Pool
	payments       paymentProvider
	media          mediaStorage
	mediaErr       error
	discovery      discoveryPolicy
	identity       *identityProtector
	identityErr    error
	atprotoOAuth   *atprotocol.OAuthClient
	atprotoErr     error
	atprotoStore   *atprotocol.OAuthStore
	atprotoFlow    atprotoLinkFlow
	atprotoFlowErr error
	lexiconCatalog *atprotocol.LexiconCatalog
	lexiconErr     error
	recordFetcher  atprotocol.RecordFetcher
	// consentCheckOverride lets tests substitute checkSendPermission with a
	// fake that returns an arbitrary (including non-sentinel, infra-shaped)
	// error, without touching the database. Left nil in production, where
	// processEmailDeliveries always calls the real checkSendPermission.
	consentCheckOverride func(ctx context.Context, workspaceID, channel, recipient, purpose string) error
	// now overrides the wall clock for shift claim and release windows in
	// tests. Nil uses time.Now.
	now    func() time.Time
	mux    *http.ServeMux
	logins *loginLimiter
	public *publicLimiter
}

func New(config Config, db *pgxpool.Pool) *App {
	media, mediaErr := newMediaStorage(config)
	identity, identityErr := newIdentityProtector(config.IdentityProtectionKey, config.IdentityProtectionKeyPrevious, config.SessionSecret)
	var atprotoOAuth *atprotocol.OAuthClient
	var atprotoErr error
	if config.ATProtoOAuthEnabled {
		atprotoOAuth, atprotoErr = atprotocol.NewOAuthClient(config.atprotoOAuthSettings())
	}
	var atprotoFlow atprotoLinkFlow
	var atprotoFlowErr error
	var atprotoStore *atprotocol.OAuthStore
	if config.ATProtoOAuthEnabled && atprotoErr == nil {
		if db == nil {
			atprotoFlowErr = errors.New("AT OAuth flow requires a database")
		} else {
			store, err := atprotocol.NewOAuthStore(db, config.IdentityProtectionKey, config.IdentityProtectionKeyPrevious, config.SessionSecret)
			if err != nil {
				atprotoFlowErr = err
			} else {
				atprotoStore = store
				atprotoFlow, atprotoFlowErr = atprotoOAuth.NewOAuthFlow(store)
			}
		}
	}
	// The admitted Lexicon catalog is loaded from disk on a best-effort
	// basis. D5/ADR 0007 has not been accepted and no production deployment
	// currently ships contracts/lexicons alongside the binary, so a missing
	// directory is expected outside test/dev environments; only the
	// public-preview endpoint (which validates against the catalog) fails
	// when it is unavailable, not application startup.
	var lexiconCatalog *atprotocol.LexiconCatalog
	var lexiconErr error
	if config.LexiconContractDir != "" {
		lexiconCatalog, lexiconErr = atprotocol.LoadLexiconCatalog(config.LexiconContractDir)
	} else {
		lexiconCatalog, lexiconErr = atprotocol.LoadEmbeddedLexiconCatalog()
	}
	a := &App{config: config, db: db, payments: newStripePaymentProvider(config.StripeSecretKey), media: media, mediaErr: mediaErr, discovery: newDiscoveryPolicy(), identity: identity, identityErr: identityErr, atprotoOAuth: atprotoOAuth, atprotoErr: atprotoErr, atprotoStore: atprotoStore, atprotoFlow: atprotoFlow, atprotoFlowErr: atprotoFlowErr, lexiconCatalog: lexiconCatalog, lexiconErr: lexiconErr, recordFetcher: atprotocol.NewIdentityRecordFetcher(), mux: http.NewServeMux(), logins: newLoginLimiter(), public: newPublicLimiter()}
	a.routes()
	return a
}

func (a *App) Handler() http.Handler {
	return a.requestLogger(noSniff(a.cors(a.limitBody(a.originGuard(a.operatorSession(a.mux))))))
}

// noSniff tells browsers to trust the content type of an answer. A server in front of the API
// can send requests to it directly, past the web server that adds the other headers.
func noSniff(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

type operatorPersonKey struct{}

// Operator namespaces require authentication before resource authorization.
// 401 lets web/native clients refresh; 403 remains an actual permission denial.
func (a *App) operatorSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		original := r
		path := r.URL.Path
		if path == "/api/workspaces" || strings.HasPrefix(path, "/api/workspaces/") || strings.HasPrefix(path, "/api/events/") {
			person, ok := a.requirePersonID(r)
			if !ok {
				writeError(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			r = r.WithContext(context.WithValue(r.Context(), operatorPersonKey{}, person))
		}
		next.ServeHTTP(w, r)
		// Preserve the server-owned route template for the outer safe logger.
		original.Pattern = r.Pattern
	})
}

func (a *App) routes() {
	a.mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	a.mux.HandleFunc("GET /api/ready", a.handleReady)
	a.mux.HandleFunc("GET /.well-known/apple-app-site-association", a.handleAppleAppSiteAssociation)
	a.mux.HandleFunc("GET /.well-known/assetlinks.json", a.handleAndroidAssetLinks)
	a.mux.HandleFunc("POST /api/auth/signup", a.limited(signupLimit, a.handleSignup))
	a.mux.HandleFunc("POST /api/auth/verify-email", a.limited(accountLimit, a.handleVerifyEmail))
	a.mux.HandleFunc("POST /api/auth/request-verification", a.limited(accountLimit, a.handleRequestVerification))
	a.mux.HandleFunc("POST /api/auth/login", a.limited(accountLimit, a.handleLogin))
	a.mux.HandleFunc("POST /api/auth/refresh", a.handleRefreshSession)
	a.mux.HandleFunc("POST /api/auth/logout", a.handleLogout)
	a.mux.HandleFunc("POST /api/auth/logout-all", a.handleLogoutAll)
	a.mux.HandleFunc("POST /api/auth/recovery/request", a.limited(accountLimit, a.handleRequestRecovery))
	a.mux.HandleFunc("POST /api/auth/recovery/complete", a.limited(accountLimit, a.handleCompleteRecovery))
	a.mux.HandleFunc("POST /api/mobile/auth/signup", a.limited(signupLimit, a.handleSignup))
	a.mux.HandleFunc("POST /api/mobile/auth/verify-email", a.limited(accountLimit, a.handleVerifyEmail))
	a.mux.HandleFunc("POST /api/mobile/auth/request-verification", a.limited(accountLimit, a.handleRequestVerification))
	a.mux.HandleFunc("POST /api/mobile/auth/login", a.limited(accountLimit, a.handleLogin))
	a.mux.HandleFunc("POST /api/mobile/auth/refresh", a.handleRefreshSession)
	a.mux.HandleFunc("POST /api/mobile/auth/logout", a.handleLogout)
	a.mux.HandleFunc("POST /api/mobile/auth/logout-all", a.handleLogoutAll)
	a.mux.HandleFunc("POST /api/mobile/auth/recovery/request", a.limited(accountLimit, a.handleRequestRecovery))
	a.mux.HandleFunc("POST /api/mobile/auth/recovery/complete", a.limited(accountLimit, a.handleCompleteRecovery))
	a.mux.HandleFunc("GET /api/me", a.handleMe)
	a.mux.HandleFunc("GET /api/me/participant-portal", a.handleGetParticipantPortal)
	a.mux.HandleFunc("GET /api/me/participant-portal/shifts.ics", a.handleGetParticipantShiftCalendar)
	a.mux.HandleFunc("GET /api/me/open-shifts", a.handleListOpenShifts)
	a.mux.HandleFunc("POST /api/me/open-shifts/{staffingID}/claim", a.handleClaimOpenShift)
	a.mux.HandleFunc("POST /api/me/open-shifts/{staffingID}/release", a.handleReleaseOpenShift)
	a.mux.HandleFunc("POST /api/me/open-shifts/{staffingID}/release-request", a.handleRequestShiftRelease)
	a.mux.HandleFunc("GET /api/debug/mobile-auth", a.handleMobileAuthDebug)
	a.mux.HandleFunc("GET /api/dev/email-outbox", a.handleDevEmailOutbox)
	a.mux.HandleFunc("GET /api/v1/auth/atproto/client-metadata", a.handleATProtoClientMetadata)
	a.mux.HandleFunc("GET /api/v1/auth/atproto/jwks", a.handleATProtoJWKS)
	a.mux.HandleFunc("POST /api/v1/auth/atproto/start", a.limitedPerson(lookupLimit, a.handleATProtoStart))
	a.mux.HandleFunc("GET "+atprotoCallbackPath, a.handleATProtoCallback)
	a.mux.HandleFunc("GET /api/v1/auth/atproto/links", a.handleATProtoLinks)
	a.mux.HandleFunc("DELETE /api/v1/auth/atproto/links/{did}", a.handleATProtoUnlink)
	a.mux.HandleFunc("POST /api/workspaces", a.limitedPerson(workspaceLimit, a.handleCreateWorkspace))
	a.mux.HandleFunc("GET /api/workspaces/current", a.handleCurrentWorkspace)
	a.mux.HandleFunc("GET /api/workspaces/{workspaceID}", a.handleGetWorkspace)
	a.mux.HandleFunc("GET /api/workspaces/{workspaceID}/event-templates", a.handleListEventTemplates)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/event-templates", a.handleCreateEventTemplate)
	a.mux.HandleFunc("PATCH /api/workspaces/{workspaceID}/event-templates/{templateID}", a.handleUpdateEventTemplate)
	a.mux.HandleFunc("DELETE /api/workspaces/{workspaceID}/event-templates/{templateID}", a.handleDeleteEventTemplate)
	a.mux.HandleFunc("GET /api/workspaces/{workspaceID}/contacts", a.handleListContacts)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/contacts", a.handleCreateContact)
	a.mux.HandleFunc("PATCH /api/workspaces/{workspaceID}/contacts/{contactID}", a.handleUpdateContact)
	a.mux.HandleFunc("GET /api/workspaces/{workspaceID}/commitments", a.handleListWorkspaceCommitments)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/commitments", a.handleCreateCommitment)
	a.mux.HandleFunc("PATCH /api/workspaces/{workspaceID}/commitments/{commitmentID}", a.handleUpdateCommitment)
	a.mux.HandleFunc("GET /api/workspaces/{workspaceID}/reminders", a.handleListWorkspaceReminders)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/reminders/sweep", a.handleSweepWorkspaceReminders)
	a.mux.HandleFunc("GET /api/workspaces/{workspaceID}/archives", a.handleListWorkspaceArchives)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/invitations", a.handleCreateInvitation)
	a.mux.HandleFunc("DELETE /api/workspaces/{workspaceID}/invitations/{invitationID}", a.handleCancelInvitation)
	a.mux.HandleFunc("POST /api/invitations/{token}/accept", a.handleAcceptInvitation)
	a.mux.HandleFunc("POST /api/me/invitations/{invitationID}/accept", a.handleAcceptMyInvitation)
	a.mux.HandleFunc("DELETE /api/me/invitations/{invitationID}", a.handleDeclineInvitation)
	a.mux.HandleFunc("DELETE /api/workspaces/{workspaceID}/members/{memberID}", a.handleRemoveMember)
	a.mux.HandleFunc("PATCH /api/workspaces/{workspaceID}/members/{memberID}", a.handleUpdateWorkspaceMember)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/members/{memberID}/revoke", a.handleRevokeWorkspaceMember)
	a.mux.HandleFunc("GET /api/workspaces/{workspaceID}/delegations", a.handleListDelegations)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/delegations", a.handleCreateDelegation)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/delegations/{delegationID}/revoke", a.handleRevokeDelegation)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/consent-grants", a.limitedPerson(confirmationLimit, a.handleCreateConsentGrant))
	a.mux.HandleFunc("GET /api/workspaces/{workspaceID}/consent-grants", a.handleListConsentGrants)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/consent-grants/{grantID}/withdraw", a.handleOperatorWithdrawConsentGrant)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/announcements", a.handleCreateAnnouncement)
	a.mux.HandleFunc("GET /api/workspaces/{workspaceID}/announcements", a.handleListAnnouncements)
	a.mux.HandleFunc("GET /api/workspaces/{workspaceID}/announcements/{announcementID}", a.handleGetAnnouncement)
	a.mux.HandleFunc("PATCH /api/workspaces/{workspaceID}/announcements/{announcementID}", a.handleUpdateAnnouncement)
	a.mux.HandleFunc("GET /api/workspaces/{workspaceID}/announcements/{announcementID}/preview", a.handlePreviewAnnouncement)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/announcements/{announcementID}/schedule", a.handleScheduleAnnouncement)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/announcements/{announcementID}/cancel", a.handleCancelAnnouncement)
	a.mux.HandleFunc("GET /api/workspaces/{workspaceID}/announcements/{announcementID}/backline-preview", a.handleBacklinePreview)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/announcements/{announcementID}/backline-handoff", a.handleCreateBacklineHandoff)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/announcements/{announcementID}/channel-handoffs/{handoffID}/retry", a.handleRetryChannelHandoff)
	a.mux.HandleFunc("GET /api/workspaces/{workspaceID}/backline-bindings", a.handleListChannelBindings)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/backline-bindings", a.handleCreateChannelBinding)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/backline-bindings/{bindingID}/revoke", a.handleRevokeChannelBinding)
	a.mux.HandleFunc("GET /api/workspaces/{workspaceID}/listmonk-bindings", a.handleListListmonkBindings)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/listmonk-bindings", a.handleCreateListmonkBinding)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/listmonk-bindings/{bindingID}/revoke", a.handleRevokeListmonkBinding)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/listmonk-bindings/{bindingID}/kork-grants", a.handleImportKorkGrant)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/announcements/{announcementID}/listmonk-deliveries/retry", a.handleRetryListmonkDeliveries)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/cultural-imports/preview", a.handleCreateCulturalImportPreview)
	a.mux.HandleFunc("GET /api/workspaces/{workspaceID}/cultural-imports/{importID}", a.handleGetCulturalImportPreview)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/cultural-imports/apply", a.handleApplyCulturalImport)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/cultural-import-actions/{actionID}/rollback", a.handleRollbackCulturalImportAction)
	a.mux.HandleFunc("GET /api/workspaces/{workspaceID}/events", a.handleListEvents)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/events", a.handleCreateEvent)
	a.mux.HandleFunc("GET /api/events/{eventID}", a.handleGetEvent)
	a.mux.HandleFunc("POST /api/events/{eventID}/apply-template", a.handleApplyEventTemplate)
	a.mux.HandleFunc("PATCH /api/events/{eventID}", a.handleUpdateEvent)
	a.mux.HandleFunc("POST /api/events/{eventID}/image", a.limitedPerson(pictureLimit, a.handleUploadEventImage))
	a.mux.HandleFunc("POST /api/events/{eventID}/publish", a.handlePublishEvent)
	a.mux.HandleFunc("POST /api/events/{eventID}/test-ticket", a.handleCreateTestTicket)
	a.mux.HandleFunc("GET /api/workspaces/{workspaceID}/profiles", a.handleListCulturalProfiles)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/profiles", a.handleCreateCulturalProfile)
	a.mux.HandleFunc("PATCH /api/workspaces/{workspaceID}/profiles/{profileID}", a.handleUpdateCulturalProfile)
	a.mux.HandleFunc("GET /api/workspaces/{workspaceID}/places", a.handleListCulturalPlaces)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/places", a.handleCreateCulturalPlace)
	a.mux.HandleFunc("PATCH /api/workspaces/{workspaceID}/places/{placeID}", a.handleUpdateCulturalPlace)
	a.mux.HandleFunc("GET /api/events/{eventID}/occurrences", a.handleListEventOccurrences)
	a.mux.HandleFunc("POST /api/events/{eventID}/occurrences", a.handleCreateEventOccurrence)
	a.mux.HandleFunc("PATCH /api/events/{eventID}/occurrences/{occurrenceID}", a.handleUpdateEventOccurrence)
	a.mux.HandleFunc("POST /api/events/{eventID}/occurrences/{occurrenceID}/credits", a.handleAttachOccurrenceCredit)
	a.mux.HandleFunc("DELETE /api/events/{eventID}/occurrences/{occurrenceID}/credits/{profileID}", a.handleDetachOccurrenceCredit)
	a.mux.HandleFunc("GET /api/events/{eventID}/occurrences/{occurrenceID}/public-preview", a.handleOccurrencePublicPreview)
	a.mux.HandleFunc("GET /api/events/{eventID}/occurrences/{occurrenceID}/external-ticket-handoff", a.handleGetExternalTicketHandoff)
	a.mux.HandleFunc("PUT /api/events/{eventID}/occurrences/{occurrenceID}/external-ticket-handoff", a.handlePutExternalTicketHandoff)
	a.mux.HandleFunc("POST /api/events/{eventID}/public-links/preview", a.limitedPerson(lookupLimit, a.handlePreviewEventPublicLink))
	a.mux.HandleFunc("GET /api/events/{eventID}/public-links", a.handleListEventPublicLinks)
	a.mux.HandleFunc("POST /api/events/{eventID}/public-links", a.limitedPerson(lookupLimit, a.handleAttachEventPublicLink))
	a.mux.HandleFunc("DELETE /api/events/{eventID}/public-links/{linkID}", a.handleDetachEventPublicLink)
	a.mux.HandleFunc("POST /api/events/{eventID}/public-links/{linkID}/refresh", a.limitedPerson(lookupLimit, a.handleRefreshEventPublicLink))
	a.mux.HandleFunc("GET /api/events/{eventID}/commitments", a.handleListEventCommitments)
	a.mux.HandleFunc("GET /api/events/{eventID}/reminders", a.handleListEventReminders)
	a.mux.HandleFunc("GET /api/events/{eventID}/notifications", a.handleListEventNotifications)
	a.mux.HandleFunc("GET /api/events/{eventID}/roles", a.handleListEventRoles)
	a.mux.HandleFunc("POST /api/events/{eventID}/roles", a.handleCreateEventRole)
	a.mux.HandleFunc("PATCH /api/events/{eventID}/roles/{roleID}", a.handleUpdateEventRole)
	a.mux.HandleFunc("GET /api/events/{eventID}/staffing", a.handleListEventStaffing)
	a.mux.HandleFunc("POST /api/events/{eventID}/staffing", a.handleCreateEventStaffing)
	a.mux.HandleFunc("PATCH /api/events/{eventID}/staffing/{staffingID}", a.handleUpdateEventStaffing)
	a.mux.HandleFunc("POST /api/events/{eventID}/staffing/{staffingID}/claims", a.handleAddStaffingClaim)
	a.mux.HandleFunc("DELETE /api/events/{eventID}/staffing/{staffingID}/claims/{claimID}", a.handleRemoveStaffingClaim)
	a.mux.HandleFunc("GET /api/events/{eventID}/role-applications", a.handleListEventRoleApplications)
	a.mux.HandleFunc("GET /api/events/{eventID}/participants", a.handleListEventParticipants)
	a.mux.HandleFunc("PATCH /api/events/{eventID}/role-applications/{applicationID}", a.handleReviewEventRoleApplication)
	a.mux.HandleFunc("POST /api/events/{eventID}/cancel", a.handleCancelEvent)
	a.mux.HandleFunc("POST /api/events/{eventID}/postpone", a.handlePostponeEvent)
	a.mux.HandleFunc("POST /api/events/{eventID}/move", a.handleMoveEvent)
	a.mux.HandleFunc("GET /api/events/{eventID}/cancellation-email", a.handleEventEmails(a.cancellationEmails))
	a.mux.HandleFunc("POST /api/events/{eventID}/cancellation-email", a.handleEventEmails(a.cancellationEmails))
	a.mux.HandleFunc("GET /api/events/{eventID}/postponement-email", a.handleEventEmails(a.postponementEmails))
	a.mux.HandleFunc("POST /api/events/{eventID}/postponement-email", a.handleEventEmails(a.postponementEmails))
	a.mux.HandleFunc("GET /api/events/{eventID}/move-email", a.handleEventEmails(a.moveEmails))
	a.mux.HandleFunc("POST /api/events/{eventID}/move-email", a.handleEventEmails(a.moveEmails))
	a.mux.HandleFunc("POST /api/events/{eventID}/end-of-night", a.handleEndOfNight)
	a.mux.HandleFunc("GET /api/events/{eventID}/lifecycle-intents", a.handleListLifecycleIntents)
	a.mux.HandleFunc("POST /api/events/{eventID}/lifecycle-intents", a.handleCreateLifecycleIntent)
	a.mux.HandleFunc("POST /api/events/{eventID}/lifecycle-intents/{changeID}/supersede", a.handleSupersedeLifecycleIntent)
	a.mux.HandleFunc("POST /api/events/{eventID}/lifecycle-intents/{changeID}/notice-preview", a.handlePreviewLifecycleNotice)
	a.mux.HandleFunc("POST /api/events/{eventID}/lifecycle-intents/{changeID}/notice", a.handleApproveLifecycleNotice)
	a.mux.HandleFunc("GET /api/events/{eventID}/lifecycle-intents/{changeID}/notice", a.handleGetLifecycleNotice)
	a.mux.HandleFunc("POST /api/events/{eventID}/lifecycle-intents/{changeID}/notice/reviews", a.handleReviewLifecycleNotice)
	a.mux.HandleFunc("GET /api/events/{eventID}/report", a.handleGetReport)
	a.mux.HandleFunc("GET /api/events/{eventID}/exports/settlement.csv", a.handleGetSettlementCSV)
	a.mux.HandleFunc("GET /api/events/{eventID}/exports/settlement.md", a.handleSettlementMarkdown)
	a.mux.HandleFunc("GET /api/events/{eventID}/exports/settlement-print.html", a.handleSettlementPrint)
	a.mux.HandleFunc("GET /api/events/{eventID}/archive", a.handleGetArchive)
	a.mux.HandleFunc("GET /api/events/{eventID}/public-archive-items", a.handleListPublicArchiveItems)
	a.mux.HandleFunc("POST /api/events/{eventID}/public-archive-items", a.handleCreatePublicArchiveItem)
	a.mux.HandleFunc("POST /api/events/{eventID}/public-archive-items/{itemID}/unavailable", a.handleUnavailablePublicArchiveItem)
	a.mux.HandleFunc("POST /api/events/{eventID}/public-archive-items/{itemID}/correct", a.handleCorrectPublicArchiveItem)
	a.mux.HandleFunc("POST /api/events/{eventID}/archive/notes", a.handleCreateArchiveNote)
	a.mux.HandleFunc("POST /api/events/{eventID}/archive/seed-draft", a.handleSeedDraftFromArchive)
	a.mux.HandleFunc("GET /api/events/{eventID}/settlement", a.handleGetSettlement)
	a.mux.HandleFunc("GET /api/events/{eventID}/payment-problems", a.handleListPaymentProblems)
	a.mux.HandleFunc("POST /api/events/{eventID}/payment-problems/{problemID}/handled", a.handlePaymentProblemHandled)
	a.mux.HandleFunc("GET /api/events/{eventID}/paid-tickets", a.handleListPaidTickets)
	a.mux.HandleFunc("POST /api/events/{eventID}/paid-tickets/{ticketID}/refund", a.handleRefundTicket)
	a.mux.HandleFunc("POST /api/events/{eventID}/paid-tickets/{ticketID}/paid-back", a.handleTicketPaidBack)
	a.mux.HandleFunc("GET /api/events/{eventID}/free-tickets", a.handleListFreeTickets)
	a.mux.HandleFunc("POST /api/events/{eventID}/free-tickets/{ticketID}/cancel", a.handleCancelFreeTicket)
	a.mux.HandleFunc("POST /api/events/{eventID}/settlement/finalize", a.handleFinalizeSettlement)
	a.mux.HandleFunc("POST /api/events/{eventID}/settlement/adjustments", a.handleCreateSettlementAdjustment)
	a.mux.HandleFunc("GET /api/events/{eventID}/money-summary", a.handleGetMoneySummary)
	a.mux.HandleFunc("POST /api/events/{eventID}/money-summary/preview", a.handlePreviewMoneySummary)
	a.mux.HandleFunc("PUT /api/events/{eventID}/money-summary", a.handlePublishMoneySummary)
	a.mux.HandleFunc("DELETE /api/events/{eventID}/money-summary", a.handleWithdrawMoneySummary)
	a.mux.HandleFunc("GET /api/workspaces/{workspaceID}/venue-access", a.handleListVenueAccessPlaces)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/venue-access", a.handleCreateVenueAccessPlace)
	a.mux.HandleFunc("GET /api/workspaces/{workspaceID}/places/{placeID}/access-info", a.handleGetEventAccess)
	a.mux.HandleFunc("GET /api/workspaces/{workspaceID}/places/{placeID}/access-info/{topic}/history", a.handleGetEventAccessHistory)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/places/{placeID}/access-info/{topic}", a.handleCreateEventAccessRevision)
	a.mux.HandleFunc("GET /api/events/{eventID}/access-info/occurrences", a.handleListAccessComparisonOccurrences)
	a.mux.HandleFunc("GET /api/events/{eventID}/access-info/occurrences/{occurrenceID}/comparison", a.handleGetOccurrenceAccessComparison)
	a.mux.HandleFunc("GET /api/events/{eventID}/access-info", a.handleGetEventAccess)
	a.mux.HandleFunc("GET /api/events/{eventID}/access-info/{topic}/history", a.handleGetEventAccessHistory)
	a.mux.HandleFunc("POST /api/events/{eventID}/access-info/{topic}", a.handleCreateEventAccessRevision)
	a.mux.HandleFunc("GET /api/events/{eventID}/finance-lines", a.handleListEventFinanceLines)
	a.mux.HandleFunc("POST /api/events/{eventID}/finance-lines", a.handleCreateEventFinanceLine)
	a.mux.HandleFunc("GET /api/public/discovery/occurrences", a.handleListPublicDiscoveryOccurrences)
	a.mux.HandleFunc("GET /api/public/discovery/occurrences/{uri...}", a.handleGetPublicDiscoveryOccurrence)
	a.mux.HandleFunc("GET /api/public/events", a.handleListPublicEvents)
	a.mux.HandleFunc("GET /api/public/events/{slug}", a.handlePublicEvent)
	a.mux.HandleFunc("GET /api/public/events/{slug}/calendar.ics", a.handleEventCalendar)
	a.mux.HandleFunc("GET /api/public/events/{slug}/link-preview", a.handleEventLinkPreview)
	a.mux.HandleFunc("GET /api/public/events/{slug}/money-summary", a.handlePublicMoneySummary)
	a.mux.HandleFunc("GET /api/public/events/{slug}/roles", a.handleListPublicEventRoles)
	a.mux.HandleFunc("POST /api/public/events/{slug}/role-applications", a.limited(applicationLimit, a.handleSubmitPublicRoleApplication))
	a.mux.HandleFunc("POST /api/public/events/{slug}/reservations", a.limited(ticketLimit, a.handleReserveTicket))
	a.mux.HandleFunc("POST /api/public/events/{slug}/paid-reservations", a.limited(ticketLimit, a.handleCreatePaidReservation))
	a.mux.HandleFunc("POST /api/public/events/{slug}/ticket-emails", a.handleResendTickets)
	a.mux.HandleFunc("POST /api/public/consent/{token}/confirm", a.handleConfirmConsentGrant)
	a.mux.HandleFunc("POST /api/public/consent/{token}/withdraw", a.handleWithdrawConsentGrant)
	a.mux.HandleFunc("POST /api/stripe/webhook", a.handleStripeWebhook)
	a.mux.HandleFunc("POST /api/stripe/connect/webhook", a.handleConnectedAccountWebhook)
	a.mux.HandleFunc("GET /api/workspaces/{workspaceID}/payment-account", a.handleGetPaymentAccount)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/payment-account/check", a.handleCheckPaymentAccount)
	a.mux.HandleFunc("POST /api/workspaces/{workspaceID}/payment-account/setup", a.handleSetUpPaymentAccount)
	a.mux.HandleFunc("POST /api/resend/webhook", a.handleResendWebhook)
	a.mux.HandleFunc("POST /api/brevo/webhook", a.handleBrevoWebhook)
	a.mux.HandleFunc("POST /api/backline/receipts", a.handleBacklineReceipt)
	a.mux.HandleFunc("GET /api/tickets/{code}", a.handleGetTicket)
	a.mux.HandleFunc("POST /api/tickets/{code}/give-back", a.handleGiveBackTicket)
	a.mux.HandleFunc("GET /api/events/{eventID}/input-list", a.handleInputList)
	a.mux.HandleFunc("PUT /api/events/{eventID}/input-list/order", a.handleOrderInputList)
	a.mux.HandleFunc("PUT /api/events/{eventID}/tech-sheets/{actID}", a.handlePutTechSheet)
	a.mux.HandleFunc("DELETE /api/events/{eventID}/tech-sheets/{actID}", a.handleDeleteTechSheet)
	a.mux.HandleFunc("POST /api/events/{eventID}/tech-sheets/copy", a.handleCopyTechSheets)
	a.mux.HandleFunc("POST /api/events/{eventID}/tech-sheets/{actID}/stage-plot", a.limitedPerson(pictureLimit, a.handleUploadStagePlot))
	a.mux.HandleFunc("GET /api/events/{eventID}/tech-sheets/{actID}/stage-plot", a.handleReadStagePlot)
	a.mux.HandleFunc("DELETE /api/events/{eventID}/tech-bill/{actID}", a.handleRemoveTechBillAct)
	a.mux.HandleFunc("GET /api/events/{eventID}/polls", a.handleListAvailabilityPolls)
	a.mux.HandleFunc("POST /api/events/{eventID}/polls", a.handleCreateAvailabilityPoll)
	a.mux.HandleFunc("POST /api/events/{eventID}/polls/{pollID}/close", a.handleManageAvailabilityPoll)
	a.mux.HandleFunc("DELETE /api/events/{eventID}/polls/{pollID}", a.handleManageAvailabilityPoll)
	a.mux.HandleFunc("GET /api/availability-polls/{pollID}", a.handlePublicAvailabilityPoll)
	a.mux.HandleFunc("POST /api/availability-polls/{pollID}/responses", a.handleAnswerAvailabilityPoll)
	a.mux.HandleFunc("GET /api/events/{eventID}/door-links", a.handleListDoorLinks)
	a.mux.HandleFunc("POST /api/events/{eventID}/door-links", a.handleCreateDoorLink)
	a.mux.HandleFunc("DELETE /api/events/{eventID}/door-links/{linkID}", a.handleRevokeDoorLink)
	a.mux.HandleFunc("GET /api/door-links/{eventID}/show", a.withDoorLink(a.handleDoorLinkShow))
	a.mux.HandleFunc("GET /api/door-links/{eventID}/tickets", a.withDoorLink(a.handleDoorTicketSearch))
	a.mux.HandleFunc("POST /api/door-links/{eventID}/check-ins", a.withDoorLink(a.handleDoorCheckIn))
	a.mux.HandleFunc("GET /api/events/{eventID}/door/tickets", a.handleDoorTicketSearch)
	a.mux.HandleFunc("POST /api/events/{eventID}/door/check-ins", a.handleDoorCheckIn)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func (a *App) handleReady(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := a.db.Ping(ctx); err != nil {
		writeError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (a *App) originGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requestNeedsOriginCheck(r) && !a.allowedOrigin(r) {
			writeError(w, http.StatusForbidden, "origin not allowed")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" && a.allowedOrigin(r) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, "+authTokenHeader+", "+refreshTokenHeader)
			w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Expose-Headers", authTokenHeader+", "+refreshTokenHeader)
			w.Header().Add("Vary", "Origin")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(body []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(body)
}

func (a *App) requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		// Paths include bearer ticket/invitation values and linked DIDs. Log
		// only the server-owned route template, never user-supplied URLs. A
		// denied or unmatched request may not have reached the mux at all.
		route := r.Pattern
		if route == "" {
			route = "unmatched"
		}
		log.Printf("method=%s route=%q status=%d duration=%s", r.Method, route, recorder.status, time.Since(started).Round(time.Millisecond))
	})
}

func requestNeedsOriginCheck(r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return false
	}
	return r.Header.Get("Origin") != ""
}

func (a *App) allowedOrigin(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return false
	}
	if strings.EqualFold(parsed.Host, r.Host) {
		return true
	}
	if a.isDevelopment() && isLocalDevOrigin(parsed) {
		return true
	}
	publicWebURL := strings.TrimSpace(a.config.PublicWebURL)
	if publicWebURL == "" {
		return false
	}
	publicParsed, err := url.Parse(publicWebURL)
	if err != nil || publicParsed.Scheme == "" || publicParsed.Host == "" {
		return false
	}
	return strings.EqualFold(parsed.Scheme, publicParsed.Scheme) && strings.EqualFold(parsed.Host, publicParsed.Host)
}

func (a *App) isDevelopment() bool {
	return strings.EqualFold(strings.TrimSpace(a.config.AppEnv), "development")
}

func isLocalDevOrigin(origin *url.URL) bool {
	if origin.Scheme != "http" && origin.Scheme != "https" {
		return false
	}
	hostname := strings.ToLower(origin.Hostname())
	return hostname == "localhost" || hostname == "127.0.0.1" || hostname == "::1"
}
