package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
)

// responseTypes names the generated type each route replies with. Routes with a
// small inline reply, such as {"ok": true}, are not listed.
var responseTypes = map[string]string{
	"POST /api/auth/login":                                                                                 "CurrentUserDTO",
	"POST /api/auth/signup":                                                                                "SignupResultDTO",
	"POST /api/auth/verify-email":                                                                          "CurrentUserDTO",
	"GET /api/availability-polls/{pollID}":                                                                 "AvailabilityPollDTO",
	"GET /api/debug/mobile-auth":                                                                           "MobileAuthDebugDTO",
	"GET /api/dev/email-outbox":                                                                            "DevEmailOutboxMessageDTO[]",
	"POST /api/door-links/{eventID}/check-ins":                                                             "DoorTicketDTO",
	"GET /api/door-links/{eventID}/show":                                                                   "DoorShowDTO",
	"GET /api/door-links/{eventID}/tickets":                                                                "DoorTicketDTO[]",
	"GET /api/events/{eventID}":                                                                            "EventDTO",
	"PATCH /api/events/{eventID}":                                                                          "EventDTO",
	"GET /api/events/{eventID}/access-info":                                                                "AccessWorksheetDTO",
	"GET /api/events/{eventID}/access-info/occurrences":                                                    "AccessComparisonOccurrenceDTO[]",
	"GET /api/events/{eventID}/access-info/occurrences/{occurrenceID}/comparison":                          "OccurrenceAccessComparisonDTO",
	"POST /api/events/{eventID}/access-info/{topic}":                                                       "AccessInformationRevisionDTO",
	"GET /api/events/{eventID}/access-info/{topic}/history":                                                "EventAccessHistoryDTO",
	"POST /api/events/{eventID}/apply-template":                                                            "EventDTO",
	"GET /api/events/{eventID}/archive":                                                                    "EventArchiveDTO",
	"POST /api/events/{eventID}/archive/notes":                                                             "EventArchiveDTO",
	"POST /api/events/{eventID}/archive/seed-draft":                                                        "EventDTO",
	"GET /api/events/{eventID}/commitments":                                                                "CommitmentDTO[]",
	"GET /api/events/{eventID}/door-links":                                                                 "DoorLinkDTO[]",
	"POST /api/events/{eventID}/door/check-ins":                                                            "DoorTicketDTO",
	"GET /api/events/{eventID}/door/tickets":                                                               "DoorTicketDTO[]",
	"POST /api/events/{eventID}/cancel":                                                                    "EventDTO",
	"POST /api/events/{eventID}/postpone":                                                                  "EventDTO",
	"POST /api/events/{eventID}/move":                                                                      "EventDTO",
	"GET /api/events/{eventID}/cancellation-email":                                                         "EventEmailsDTO",
	"POST /api/events/{eventID}/cancellation-email":                                                        "EventEmailsDTO",
	"GET /api/events/{eventID}/postponement-email":                                                         "EventEmailsDTO",
	"POST /api/events/{eventID}/postponement-email":                                                        "EventEmailsDTO",
	"GET /api/events/{eventID}/move-email":                                                                 "EventEmailsDTO",
	"POST /api/events/{eventID}/move-email":                                                                "EventEmailsDTO",
	"POST /api/events/{eventID}/end-of-night":                                                              "EventReportDTO",
	"GET /api/events/{eventID}/finance-lines":                                                              "EventFinanceLineDTO[]",
	"POST /api/events/{eventID}/finance-lines":                                                             "EventFinanceLineDTO",
	"POST /api/events/{eventID}/image":                                                                     "EventDTO",
	"GET /api/events/{eventID}/input-list":                                                                 "EventInputListDTO",
	"GET /api/events/{eventID}/lifecycle-intents":                                                          "LifecycleIntentDTO[]",
	"POST /api/events/{eventID}/lifecycle-intents":                                                         "LifecycleIntentDTO",
	"GET /api/events/{eventID}/lifecycle-intents/{changeID}/notice":                                        "LifecycleNoticeDTO",
	"POST /api/events/{eventID}/lifecycle-intents/{changeID}/notice":                                       "LifecycleNoticeDTO",
	"POST /api/events/{eventID}/lifecycle-intents/{changeID}/notice-preview":                               "LifecycleNoticePreviewDTO",
	"POST /api/events/{eventID}/lifecycle-intents/{changeID}/notice/reviews":                               "LifecycleNoticeDTO",
	"POST /api/events/{eventID}/lifecycle-intents/{changeID}/supersede":                                    "LifecycleIntentDTO",
	"GET /api/events/{eventID}/money-summary":                                                              "MoneySummaryDraftDTO",
	"PUT /api/events/{eventID}/money-summary":                                                              "MoneySummaryDraftDTO",
	"POST /api/events/{eventID}/money-summary/preview":                                                     "PublicMoneySummaryDTO",
	"GET /api/events/{eventID}/notifications":                                                              "NotificationEventDTO[]",
	"GET /api/events/{eventID}/occurrences":                                                                "EventOccurrenceDTO[]",
	"POST /api/events/{eventID}/occurrences":                                                               "EventOccurrenceDTO",
	"PATCH /api/events/{eventID}/occurrences/{occurrenceID}":                                               "EventOccurrenceDTO",
	"POST /api/events/{eventID}/occurrences/{occurrenceID}/credits":                                        "EventOccurrenceDTO",
	"DELETE /api/events/{eventID}/occurrences/{occurrenceID}/credits/{profileID}":                          "EventOccurrenceDTO",
	"GET /api/events/{eventID}/participants":                                                               "EventParticipantDTO[]",
	"GET /api/events/{eventID}/free-tickets":                                                               "FreeTicketDTO[]",
	"GET /api/events/{eventID}/paid-tickets":                                                               "PaidTicketDTO[]",
	"POST /api/events/{eventID}/paid-tickets/{ticketID}/refund":                                            "PaidTicketDTO",
	"POST /api/events/{eventID}/paid-tickets/{ticketID}/paid-back":                                         "PaidTicketDTO",
	"GET /api/events/{eventID}/payment-problems":                                                           "PaymentProblemDTO[]",
	"POST /api/events/{eventID}/payment-problems/{problemID}/handled":                                      "PaymentProblemDTO[]",
	"GET /api/events/{eventID}/polls":                                                                      "AvailabilityPollDTO[]",
	"GET /api/events/{eventID}/public-archive-items":                                                       "PublicArchiveItemDTO[]",
	"POST /api/events/{eventID}/public-archive-items":                                                      "PublicArchiveItemDTO",
	"POST /api/events/{eventID}/public-archive-items/{itemID}/correct":                                     "PublicArchiveItemDTO",
	"POST /api/events/{eventID}/publish":                                                                   "EventDTO",
	"GET /api/events/{eventID}/reminders":                                                                  "ReminderEventDTO[]",
	"GET /api/events/{eventID}/report":                                                                     "EventReportDTO",
	"GET /api/events/{eventID}/role-applications":                                                          "EventRoleApplicationDTO[]",
	"PATCH /api/events/{eventID}/role-applications/{applicationID}":                                        "EventRoleApplicationDTO",
	"GET /api/events/{eventID}/roles":                                                                      "EventRoleDTO[]",
	"POST /api/events/{eventID}/roles":                                                                     "EventRoleDTO",
	"PATCH /api/events/{eventID}/roles/{roleID}":                                                           "EventRoleDTO",
	"GET /api/events/{eventID}/settlement":                                                                 "EventSettlementDTO",
	"POST /api/events/{eventID}/settlement/adjustments":                                                    "EventSettlementDTO",
	"POST /api/events/{eventID}/settlement/finalize":                                                       "EventSettlementDTO",
	"GET /api/events/{eventID}/staffing":                                                                   "EventStaffingItemDTO[]",
	"POST /api/events/{eventID}/staffing":                                                                  "EventStaffingItemDTO",
	"PATCH /api/events/{eventID}/staffing/{staffingID}":                                                    "EventStaffingItemDTO",
	"POST /api/events/{eventID}/staffing/{staffingID}/claims":                                              "EventStaffingItemDTO",
	"DELETE /api/events/{eventID}/staffing/{staffingID}/claims/{claimID}":                                  "EventStaffingItemDTO",
	"POST /api/events/{eventID}/test-ticket":                                                               "TicketDTO",
	"GET /api/me":                                                                                          "CurrentUserDTO",
	"GET /api/me/open-shifts":                                                                              "ParticipantOpenShiftDTO[]",
	"POST /api/me/open-shifts/{staffingID}/claim":                                                          "ParticipantOpenShiftDTO",
	"POST /api/me/open-shifts/{staffingID}/release":                                                        "ParticipantOpenShiftDTO",
	"GET /api/me/participant-portal":                                                                       "ParticipantPortalDTO",
	"POST /api/mobile/auth/login":                                                                          "CurrentUserDTO",
	"POST /api/mobile/auth/signup":                                                                         "SignupResultDTO",
	"POST /api/mobile/auth/verify-email":                                                                   "CurrentUserDTO",
	"GET /api/public/discovery/occurrences":                                                                "PublicDiscoveryOccurrenceDTO[]",
	"GET /api/public/discovery/occurrences/{uri...}":                                                       "PublicDiscoveryOccurrenceDTO",
	"GET /api/public/events":                                                                               "PublicEventSummaryDTO[]",
	"GET /api/public/events/{slug}":                                                                        "PublicEventDTO",
	"GET /api/public/events/{slug}/money-summary":                                                          "PublicClosedShowDTO",
	"POST /api/public/events/{slug}/paid-reservations":                                                     "PaidReservationDTO",
	"POST /api/public/events/{slug}/reservations":                                                          "TicketReservationDTO",
	"POST /api/public/events/{slug}/role-applications":                                                     "EventRoleApplicationDTO",
	"GET /api/public/events/{slug}/roles":                                                                  "EventRoleDTO[]",
	"GET /api/tickets/{code}":                                                                              "TicketDTO",
	"POST /api/tickets/{code}/give-back":                                                                   "TicketDTO",
	"GET /api/v1/auth/atproto/links":                                                                       "ATProtoLinksDTO",
	"POST /api/v1/auth/atproto/start":                                                                      "ATProtoStartDTO",
	"POST /api/workspaces":                                                                                 "WorkspaceDTO",
	"GET /api/workspaces/current":                                                                          "CurrentWorkspaceDTO",
	"GET /api/workspaces/{workspaceID}":                                                                    "CurrentWorkspaceDTO",
	"GET /api/workspaces/{workspaceID}/consent-grants":                                                     "ConsentGrantDTO[]",
	"GET /api/workspaces/{workspaceID}/announcements":                                                      "AnnouncementDTO[]",
	"POST /api/workspaces/{workspaceID}/announcements":                                                     "AnnouncementDTO",
	"GET /api/workspaces/{workspaceID}/announcements/{announcementID}":                                     "AnnouncementDTO",
	"PATCH /api/workspaces/{workspaceID}/announcements/{announcementID}":                                   "AnnouncementDTO",
	"POST /api/workspaces/{workspaceID}/announcements/{announcementID}/backline-handoff":                   "ChannelHandoffDTO",
	"GET /api/workspaces/{workspaceID}/announcements/{announcementID}/backline-preview":                    "BacklinePreviewDTO",
	"POST /api/workspaces/{workspaceID}/announcements/{announcementID}/cancel":                             "AnnouncementDTO",
	"POST /api/workspaces/{workspaceID}/announcements/{announcementID}/channel-handoffs/{handoffID}/retry": "ChannelHandoffDTO",
	"GET /api/workspaces/{workspaceID}/announcements/{announcementID}/preview":                             "AnnouncementPreviewDTO",
	"POST /api/workspaces/{workspaceID}/announcements/{announcementID}/schedule":                           "AnnouncementDTO",
	"GET /api/workspaces/{workspaceID}/archives":                                                           "WorkspaceArchiveSummaryDTO[]",
	"GET /api/workspaces/{workspaceID}/backline-bindings":                                                  "ChannelBindingDTO[]",
	"POST /api/workspaces/{workspaceID}/backline-bindings":                                                 "ChannelBindingDTO",
	"POST /api/workspaces/{workspaceID}/backline-bindings/{bindingID}/revoke":                              "ChannelBindingDTO",
	"GET /api/workspaces/{workspaceID}/commitments":                                                        "CommitmentDTO[]",
	"POST /api/workspaces/{workspaceID}/commitments":                                                       "CommitmentDTO",
	"PATCH /api/workspaces/{workspaceID}/commitments/{commitmentID}":                                       "CommitmentDTO",
	"GET /api/workspaces/{workspaceID}/contacts":                                                           "ContactDTO[]",
	"POST /api/workspaces/{workspaceID}/contacts":                                                          "ContactDTO",
	"PATCH /api/workspaces/{workspaceID}/contacts/{contactID}":                                             "ContactDTO",
	"POST /api/workspaces/{workspaceID}/cultural-imports/apply":                                            "CulturalImportActionDTO",
	"POST /api/workspaces/{workspaceID}/cultural-imports/preview":                                          "CulturalImportPreviewDTO",
	"GET /api/workspaces/{workspaceID}/cultural-imports/{importID}":                                        "CulturalImportPreviewDTO",
	"GET /api/workspaces/{workspaceID}/event-templates":                                                    "EventTemplateDTO[]",
	"POST /api/workspaces/{workspaceID}/event-templates":                                                   "EventTemplateDTO",
	"PATCH /api/workspaces/{workspaceID}/event-templates/{templateID}":                                     "EventTemplateDTO",
	"GET /api/workspaces/{workspaceID}/events":                                                             "EventDTO[]",
	"POST /api/workspaces/{workspaceID}/events":                                                            "EventDTO",
	"POST /api/invitations/{token}/accept":                                                                 "WorkspaceDTO",
	"POST /api/me/invitations/{invitationID}/accept":                                                       "WorkspaceDTO",
	"POST /api/workspaces/{workspaceID}/invitations":                                                       "InvitationCreatedDTO",
	"GET /api/workspaces/{workspaceID}/listmonk-bindings":                                                  "ListmonkBindingDTO[]",
	"POST /api/workspaces/{workspaceID}/listmonk-bindings":                                                 "ListmonkBindingDTO",
	"POST /api/workspaces/{workspaceID}/listmonk-bindings/{bindingID}/revoke":                              "ListmonkBindingDTO",
	"PATCH /api/workspaces/{workspaceID}/members/{memberID}":                                               "MemberAuthorityDTO",
	"GET /api/workspaces/{workspaceID}/payment-account":                                                    "PaymentAccountDTO",
	"POST /api/workspaces/{workspaceID}/payment-account/check":                                             "PaymentAccountDTO",
	"POST /api/workspaces/{workspaceID}/payment-account/setup":                                             "PaymentAccountSetupDTO",
	"GET /api/workspaces/{workspaceID}/places/{placeID}/access-info":                                       "AccessWorksheetDTO",
	"POST /api/workspaces/{workspaceID}/places/{placeID}/access-info/{topic}":                              "AccessInformationRevisionDTO",
	"GET /api/workspaces/{workspaceID}/places/{placeID}/access-info/{topic}/history":                       "EventAccessHistoryDTO",
	"GET /api/workspaces/{workspaceID}/profiles":                                                           "CulturalProfileDTO[]",
	"POST /api/workspaces/{workspaceID}/profiles":                                                          "CulturalProfileDTO",
	"PATCH /api/workspaces/{workspaceID}/profiles/{profileID}":                                             "CulturalProfileDTO",
	"GET /api/workspaces/{workspaceID}/reminders":                                                          "ReminderEventDTO[]",
	"GET /api/workspaces/{workspaceID}/venue-access":                                                       "VenueAccessPlaceIndexDTO",
	"POST /api/workspaces/{workspaceID}/venue-access":                                                      "VenueAccessPlaceDTO",
}

// checkResponseType compares a successful JSON reply with the type the web uses
// for it. The shared request helpers call it for every request.
func checkResponseType(t *testing.T, app *App, req *http.Request, rec *httptest.ResponseRecorder) {
	t.Helper()
	_, route := app.mux.Handler(req)
	tsType, ok := responseTypes[route]
	if !ok || rec.Code < 200 || rec.Code > 299 || rec.Body.Len() == 0 {
		return
	}
	var value any
	if err := json.Unmarshal(rec.Body.Bytes(), &value); err != nil {
		t.Errorf("%s: %v", route, err)
		return
	}
	assertMatchesTS(t, route+" "+tsType, tsType, value)
}

func TestResponseTypesNameRealRoutes(t *testing.T) {
	registered := registeredRoutes(t)
	for route, tsType := range responseTypes {
		if !registered[route] {
			t.Errorf("%s is not a route", route)
		}
		if _, ok := apiTypes[strings.TrimSuffix(tsType, "[]")]; !ok {
			t.Errorf("%s names %s, which is not in apiTypes", route, tsType)
		}
	}
}

func registeredRoutes(t *testing.T) map[string]bool {
	t.Helper()
	source, err := os.ReadFile("app.go")
	if err != nil {
		t.Fatal(err)
	}
	routes := map[string]bool{}
	for _, match := range regexp.MustCompile(`HandleFunc\("([^"]+)"`).FindAllStringSubmatch(string(source), -1) {
		routes[match[1]] = true
	}
	return routes
}
