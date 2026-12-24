package app

import (
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// apiTypes are the responses whose TypeScript types come from Go, by TypeScript
// name. A nested struct must be listed too. After changing one of them, run
// make api-types.
var apiTypes = map[string]any{
	"ATProtoLinkDTO":                atprotoLinkDTO{},
	"ATProtoLinksDTO":               atprotoLinksResponse{},
	"ATProtoStartDTO":               atprotoStartResponse{},
	"AccessComparisonOccurrenceDTO": accessComparisonOccurrenceDTO{},
	"AccessInformationRevisionDTO":  eventAccessRevisionDTO{},
	"AccessWorksheetDTO":            eventAccessWorksheetDTO{},
	"ActInputDTO":                   actInputDTO{},
	"ActTechSheetDTO":               actTechSheetDTO{},
	"AnnouncementDTO":               announcementDTO{},
	"AnnouncementPreviewDTO":        announcementPreviewDTO{},
	"AvailabilityOptionDTO":         availabilityOption{},
	"AvailabilityPollDTO":           availabilityPoll{},
	"AvailabilityResponseDTO":       availabilityResponse{},
	"BacklinePreviewDTO":            backlinePreviewDTO{},
	"EventEmailDTO":                 eventEmailDTO{},
	"EventEmailsDTO":                eventEmailsDTO{},
	"ChannelBindingDTO":             channelBindingDTO{},
	"ChannelHandoffDTO":             channelHandoffDTO{},
	"CommitmentDTO":                 commitmentDTO{},
	"ContactDTO":                    contactDTO{},
	"CulturalImportActionDTO":       culturalImportActionDTO{},
	"CulturalImportCandidateDTO":    culturalImportCandidateDTO{},
	"CulturalImportMatchDTO":        culturalImportMatchDTO{},
	"CulturalImportPreviewDTO":      culturalImportPreviewDTO{},
	"CulturalImportPreviewErrorDTO": culturalImportPreviewErrorDTO{},
	"CulturalProfileDTO":            culturalProfileDTO{},
	"ConsentGrantDTO":               consentGrantDTO{},
	"CurrentUserDTO":                CurrentUserDTO{},
	"CurrentWorkspaceDTO":           currentWorkspaceDTO{},
	"DevEmailOutboxMessageDTO":      emailOutboxDTO{},
	"DoorLinkCheckInsDTO":           doorLinkCheckIns{},
	"DoorLinkDTO":                   doorLinkDTO{},
	"DoorShowDTO":                   doorShowDTO{},
	"DoorTicketDTO":                 doorTicketDTO{},
	"EventAccessHistoryDTO":         eventAccessHistoryDTO{},
	"EventArchiveDTO":               eventArchiveDTO{},
	"EventArchiveNoteDTO":           eventArchiveNoteDTO{},
	"EventArchiveParticipantDTO":    eventArchiveParticipantDTO{},
	"EventArchiveStaffingItemDTO":   eventArchiveStaffingItemDTO{},
	"EventDTO":                      eventDTO{},
	"EventFinanceLineDTO":           financeLineDTO{},
	"EventInputListDTO":             eventInputListDTO{},
	"EventOccurrenceDTO":            eventOccurrenceDTO{},
	"EventParticipantDTO":           eventParticipantDTO{},
	"EventReportDTO":                eventReportDTO{},
	"EventRoleApplicationDTO":       eventRoleApplicationDTO{},
	"EventRoleDTO":                  eventRoleDTO{},
	"EventSettlementAdjustmentDTO":  eventSettlementAdjustmentDTO{},
	"EventSettlementDTO":            eventSettlementDTO{},
	"EventSettlementSummaryDTO":     eventSettlementSummaryDTO{},
	"EventStaffingClaimDTO":         staffingClaimDTO{},
	"EventStaffingItemDTO":          eventStaffingItemDTO{},
	"EventTemplateDTO":              eventTemplateDTO{},
	"InputChannelDTO":               inputChannelDTO{},
	"InputUseDTO":                   inputUseDTO{},
	"InvitationCreatedDTO":          invitationCreatedDTO{},
	"InvitationDTO":                 invitationDTO{},
	"KorkReceiverPolicy":            korkPolicyBody{},
	"LifecycleIntentActionDTO":      lifecycleIntentActionDTO{},
	"LifecycleIntentDTO":            lifecycleIntentDTO{},
	"LifecycleNoticeDTO":            lifecycleNoticeDTO{},
	"LifecycleNoticeDeliveryDTO":    lifecycleNoticeDeliveryDTO{},
	"LifecycleNoticePreviewDTO":     lifecycleNoticePreviewDTO{},
	"LifecycleNoticeRecipientDTO":   lifecycleNoticeRecipientDTO{},
	"LifecycleNoticeReviewDTO":      lifecycleNoticeReviewDTO{},
	"ListmonkBindingDTO":            listmonkBindingDTO{},
	"MemberAuthorityDTO":            memberAuthorityDTO{},
	"MemberDTO":                     memberDTO{},
	"MobileAuthDebugDTO":            mobileAuthDebugDTO{},
	"MoneyAmountDTO":                moneyAmountDTO{},
	"MoneySummaryDraftDTO":          moneySummaryDraftDTO{},
	"MoneySummaryEntryDTO":          moneySummaryEntryDTO{},
	"NotificationEventDTO":          notificationEventDTO{},
	"OccurrenceAccessComparisonDTO": occurrenceAccessComparisonDTO{},
	"OccurrenceCreditDTO":           occurrenceCreditDTO{},
	"PaidReservationDTO":            paidReservationResponse{},
	"ParticipantAssignmentDTO":      participantAssignmentDTO{},
	"ParticipantCommitmentDTO":      participantCommitmentDTO{},
	"ParticipantOpenShiftDTO":       participantOpenShiftDTO{},
	"ParticipantPortalDTO":          participantPortalDTO{},
	"FreeTicketDTO":                 freeTicketDTO{},
	"PaidTicketDTO":                 paidTicketDTO{},
	"PaymentProblemDTO":             paymentProblemDTO{},
	"PendingInvitationDTO":          pendingInvitationDTO{},
	"PaymentProblemTicketDTO":       paymentProblemTicketDTO{},
	"TicketRefundDTO":               ticketRefundDTO{},
	"PublicArchiveItemDTO":          publicArchiveItemDTO{},
	"PaymentAccountDTO":             paymentAccountDTO{},
	"PaymentAccountSetupDTO":        paymentAccountSetupDTO{},
	"PublicClosedShowDTO":           publicClosedShowDTO{},
	"PublicDiscoveryHandoffDTO":     discoveryHandoffDTO{},
	"PublicDiscoveryLocationDTO":    discoveryLocationDTO{},
	"PublicDiscoveryOccurrenceDTO":  discoveryOccurrenceDTO{},
	"PublicDiscoverySourceDTO":      discoverySourceDTO{},
	"PublicEventDTO":                publicEventDTO{},
	"PublicEventSummaryDTO":         publicEventSummaryDTO{},
	"PublicMoneyCategoryDTO":        publicMoneyCategoryDTO{},
	"PublicMoneyCurrencyDTO":        publicMoneyCurrencyDTO{},
	"PublicMoneySummaryDTO":         publicMoneySummaryDTO{},
	"ReminderEventDTO":              reminderEventDTO{},
	"SignupResultDTO":               signupResultDTO{},
	"TicketDTO":                     ticketDTO{},
	"TicketShowDTO":                 ticketShowDTO{},
	"TicketReservationDTO":          reservedTicketResponse{},
	"VenueAccessPlaceDTO":           venueAccessPlaceDTO{},
	"VenueAccessPlaceIndexDTO":      venueAccessPlaceIndexDTO{},
	"WorkspaceArchiveSummaryDTO":    workspaceArchiveSummaryDTO{},
	"WorkspaceDTO":                  workspaceDTO{},
	"WorkspaceSummaryDTO":           WorkspaceSummaryDTO{},
}

// Mobile gets its own copy: Expo builds only what is inside mobile/.
var apiTypesPaths = []string{"../../../web/src/api-types.gen.ts", "../../../mobile/src/api/api-types.gen.ts"}

func TestAPITypesAreCurrent(t *testing.T) {
	want := renderAPITypes(t)
	for _, path := range apiTypesPaths {
		if os.Getenv("UPDATE_API_TYPES") != "" {
			if err := os.WriteFile(path, []byte(want), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("%s does not match the Go response types; run make api-types and commit the result", path)
		}
	}
}

func TestAPITypeRules(t *testing.T) {
	type sample struct {
		Plain    string         `json:"plain"`
		Number   int64          `json:"number"`
		Choice   string         `json:"choice" enum:"a,b"`
		Nullable *string        `json:"nullable"`
		Optional *string        `json:"optional,omitempty"`
		Empty    string         `json:"empty,omitempty"`
		When     time.Time      `json:"when"`
		List     []string       `json:"list"`
		Choices  []string       `json:"choices" enum:"a,b"`
		Counts   map[string]int `json:"counts"`
		Inner    *struct {
			Flag bool `json:"flag"`
		} `json:"inner"`
		Hidden string `json:"-"`
	}
	var got []string
	for _, field := range tsFields(t, reflect.TypeFor[sample]()) {
		got = append(got, field.String())
	}
	want := []string{
		"plain: string", "number: number", "choice: 'a' | 'b'", "nullable: string | null", "optional?: string",
		"empty?: string", "when: string", "list: string[]", "choices: ('a' | 'b')[]", "counts: Record<string, number>",
		"inner: { flag: boolean } | null",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("fields = %q, want %q", got, want)
	}
}

// privateFields must never appear in these responses, whoever adds them.
var privateFields = map[string][]string{
	"FreeTicketDTO":                 {"code", "ticketUrl"},
	"ActTechSheetDTO":               {"plotObjectKey", "workspaceId", "updatedByPersonId"},
	"EventInputListDTO":             {"plotObjectKey", "updatedByPersonId"},
	"EventStaffingItemDTO":          {"ticket", "paymentStatus", "amountCents", "currency", "settlement", "contact"},
	"ParticipantAssignmentDTO":      {"notes", "assignedApplicationId", "applicantEmail", "message", "ticket", "paymentStatus", "amountCents", "currency", "settlement", "contact"},
	"ParticipantOpenShiftDTO":       {"notes", "claims", "capacity", "assigneeName", "assignedPersonId", "assignedApplicationId", "personId", "name", "email", "applicantEmail", "applicantName", "message", "ticket", "paymentStatus", "amountCents", "currency", "settlement", "contact"},
	"EventDTO":                      {"accessInfo", "accessRevisions", "accommodationRequests", "techSheets", "inputList", "monitorNotes", "stagePlotUrl"},
	"AccessInformationRevisionDTO":  {"requestKey", "requestFingerprint", "recordedByPersonId", "workspaceId"},
	"AccessWorksheetDTO":            {"streetAddress", "accessNotes", "createdByPersonId"},
	"VenueAccessPlaceDTO":           {"streetAddress", "accessNotes", "createdByPersonId", "requestKey"},
	"AccessComparisonOccurrenceDTO": {"createdByPersonId", "publicCid", "publicUri", "description"},
	"OccurrenceAccessComparisonDTO": {"requestKey", "recordedByPersonId", "accommodationRequests", "streetAddress", "accessNotes"},
	"LifecycleIntentActionDTO":      {"payload", "idempotencyKey", "leaseToken", "providerReference"},
	"LifecycleNoticeDTO":            {"providerReference", "providerCredentials", "requestKey", "leaseToken", "idempotencyKey", "ticketCode", "reason", "refundAmount"},
	"LifecycleNoticePreviewDTO":     {"decisionSnapshot", "reason", "providerReference", "providerCredentials", "requestKey", "ticketCode", "refundAmount"},
	"LifecycleIntentDTO":            {"decisionSnapshot", "requestKey", "providerCredentials", "recipient", "noticeContent", "refundAmount"},
	"EventFinanceLineDTO":           {"providerReference", "recipient", "contact", "person", "paymentCredentials"},
	"PublicEventDTO":                {"workspaceId", "ticketAllocation", "reservedCount", "checkedInCount", "staffingOpenCount", "staffingAssignedCount", "staffingCompletedCount", "staffingCancelledCount", "accessInfo", "accessRevisions", "accommodationRequests", "hiddenReason"},
	"PublicMoneySummaryDTO":         {"entries", "revision", "unpaid", "settlementId", "publishedByPersonId", "categories"},
	"PublicMoneyCategoryDTO":        {"label", "key", "count", "payee", "reason"},
	"PublicClosedShowDTO":           {"id", "workspaceId", "locationDisplay", "ticketsReserved", "paidTicketCount"},
	"PaymentProblemDTO":             {"checkoutAttemptId", "providerSessionId", "payload", "email"},
	"PaymentProblemTicketDTO":       {"code", "email", "ticketUrl", "providerSessionId"},
	"PublicArchiveItemDTO":          {"reportId", "settlementId", "ticket", "email", "amountCents", "currency", "participants", "staffingItems", "notes", "incident", "contact", "commitment"},
	"DoorShowDTO":                   {"id", "workspaceId", "reservedCount", "checkedInCount", "ticketAllocation", "hiddenReason"},
	"DoorTicketDTO":                 {"email", "amountCents", "currency", "paymentStatus", "eventId", "ticketUrl"},
	"PublicDiscoveryOccurrenceDTO":  {"ticketEmail", "contactEmail", "streetAddress", "accessNotes", "staffAssignment", "settlementDetails", "invitationToken", "oauthToken", "memberRole"},
}

func TestAPITypesOmitPrivateFields(t *testing.T) {
	for name, private := range privateFields {
		dto, ok := apiTypes[name]
		if !ok {
			t.Errorf("%s is not in apiTypes", name)
			continue
		}
		for _, field := range tsFields(t, reflect.TypeOf(dto)) {
			if slices.Contains(private, field.name) {
				t.Errorf("%s exposes private field %s", name, field.name)
			}
		}
	}
}

func renderAPITypes(t *testing.T) string {
	t.Helper()
	names := make([]string, 0, len(apiTypes))
	for name := range apiTypes {
		names = append(names, name)
	}
	slices.Sort(names)
	var out strings.Builder
	out.WriteString("// Generated from the Go response types by make api-types. Do not edit.\n")
	for _, name := range names {
		fmt.Fprintf(&out, "\nexport interface %s {\n", name)
		for _, field := range tsFields(t, reflect.TypeOf(apiTypes[name])) {
			fmt.Fprintf(&out, "  %s;\n", field)
		}
		out.WriteString("}\n")
	}
	return out.String()
}

// tsField is one property as encoding/json writes it.
type tsField struct {
	name     string
	tsType   string
	optional bool // the key can be missing (omitempty)
	nullable bool
}

func (f tsField) String() string {
	name, tsType := f.name, f.tsType
	if f.optional {
		name += "?"
	}
	if f.nullable {
		tsType += " | null"
	}
	return name + ": " + tsType
}

func tsFields(t *testing.T, structType reflect.Type) []tsField {
	t.Helper()
	var fields, embedded []tsField
	for i := range structType.NumField() {
		field := structType.Field(i)
		tag, tagged := field.Tag.Lookup("json")
		if tag == "-" {
			continue
		}
		if field.Anonymous && !tagged {
			embedded = append(embedded, tsFields(t, field.Type)...)
			continue
		}
		if !field.IsExported() {
			continue
		}
		name, options, _ := strings.Cut(tag, ",")
		if name == "" || (options != "" && options != "omitempty") {
			t.Fatalf("%s.%s: unsupported json tag %q", structType, field.Name, tag)
		}
		out := tsField{name: name, optional: options == "omitempty"}
		fieldType := field.Type
		if fieldType.Kind() == reflect.Pointer {
			// A nil pointer is left out with omitempty and null without it.
			fieldType, out.nullable = fieldType.Elem(), !out.optional
		}
		out.tsType = tsTypeOf(t, fieldType, field.Tag.Get("enum"))
		fields = append(fields, out)
	}
	// The struct's own field replaces an embedded one with the same name.
	for _, field := range embedded {
		if !slices.ContainsFunc(fields, func(own tsField) bool { return own.name == field.name }) {
			fields = append(fields, field)
		}
	}
	return fields
}

// tsTypeOf names the TypeScript type of a value. choices is the field's enum
// tag: the comma-separated values a string can have.
func tsTypeOf(t *testing.T, goType reflect.Type, choices string) string {
	t.Helper()
	if goType == reflect.TypeFor[time.Time]() {
		return "string"
	}
	switch goType.Kind() {
	case reflect.String:
		if choices != "" {
			return "'" + strings.ReplaceAll(choices, ",", "' | '") + "'"
		}
		return "string"
	case reflect.Bool:
		return "boolean"
	case reflect.Int, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Float64:
		return "number"
	case reflect.Slice:
		element := tsTypeOf(t, goType.Elem(), choices)
		if strings.Contains(element, " | ") {
			element = "(" + element + ")"
		}
		return element + "[]"
	case reflect.Map:
		return "Record<string, " + tsTypeOf(t, goType.Elem(), choices) + ">"
	case reflect.Struct:
		if goType.Name() == "" {
			var parts []string
			for _, field := range tsFields(t, goType) {
				parts = append(parts, field.String())
			}
			return "{ " + strings.Join(parts, "; ") + " }"
		}
		for name, value := range apiTypes {
			if reflect.TypeOf(value) == goType {
				return name
			}
		}
	}
	t.Fatalf("no TypeScript type for %s; list it in apiTypes", goType)
	return ""
}

// assertMatchesAPIType checks a decoded response against the generated type:
// every key is known, required keys are present, and each value has its type.
func assertMatchesAPIType(t *testing.T, name string, value any) {
	t.Helper()
	assertMatchesStruct(t, name, reflect.TypeOf(apiTypes[name]), value)
}

func assertMatchesStruct(t *testing.T, path string, structType reflect.Type, value any) {
	t.Helper()
	object, ok := value.(map[string]any)
	if !ok {
		t.Errorf("%s = %#v, want an object", path, value)
		return
	}
	known := map[string]bool{}
	for _, field := range tsFields(t, structType) {
		known[field.name] = true
		got, present := object[field.name]
		switch {
		case !present && !field.optional:
			t.Errorf("%s.%s is missing", path, field.name)
		case !present, got == nil && field.nullable:
		default:
			assertMatchesTS(t, path+"."+field.name, field.tsType, got)
		}
	}
	for key := range object {
		if !known[key] {
			t.Errorf("%s.%s is not in the generated type", path, key)
		}
	}
}

func assertMatchesTS(t *testing.T, path, tsType string, value any) {
	t.Helper()
	if element, ok := strings.CutSuffix(tsType, "[]"); ok {
		items, ok := value.([]any)
		if !ok {
			t.Errorf("%s = %#v, want %s", path, value, tsType)
		}
		for i, item := range items {
			assertMatchesTS(t, fmt.Sprintf("%s[%d]", path, i), strings.Trim(element, "()"), item)
		}
		return
	}
	if goValue, ok := apiTypes[tsType]; ok {
		assertMatchesStruct(t, path, reflect.TypeOf(goValue), value)
		return
	}
	text, isString := value.(string)
	switch {
	case tsType == "string":
		if !isString {
			t.Errorf("%s = %#v, want a string", path, value)
		}
		if _, err := time.Parse(time.RFC3339, text); strings.HasSuffix(path, "At") && err != nil {
			t.Errorf("%s = %q, want an RFC 3339 time", path, text)
		}
	case strings.HasPrefix(tsType, "'"):
		if !isString || !slices.Contains(strings.Split(tsType, " | "), "'"+text+"'") {
			t.Errorf("%s = %#v, want %s", path, value, tsType)
		}
	case tsType == "number":
		if _, ok := value.(float64); !ok {
			t.Errorf("%s = %#v, want a number", path, value)
		}
	case tsType == "boolean":
		if _, ok := value.(bool); !ok {
			t.Errorf("%s = %#v, want a boolean", path, value)
		}
	case strings.HasPrefix(tsType, "{"), strings.HasPrefix(tsType, "Record<"):
		if _, ok := value.(map[string]any); !ok {
			t.Errorf("%s = %#v, want an object", path, value)
		}
	default:
		t.Fatalf("%s has unknown type %s", path, tsType)
	}
}
