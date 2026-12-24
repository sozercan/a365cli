package commands

import (
	"slices"
	"strings"

	"github.com/sozercan/a365cli/internal/config"
)

// Effect is what running a tool does to the user's data.
type Effect int

const (
	// EffectUnknown is a tool a365 has not classified, such as one on a
	// server it has no commands for. It is treated as destructive.
	EffectUnknown Effect = iota
	// EffectRead changes nothing.
	EffectRead
	// EffectWrite creates or changes something, or notifies someone.
	EffectWrite
	// EffectDestructive removes something, or cannot be undone.
	EffectDestructive
)

// toolEffects classifies every tool a365 knows, by service. Servers publish no
// such metadata, and names mislead ("CancelEvent" is as final as a delete), so
// it is recorded here. Tests keep it complete against the schema snapshot.
var toolEffects = map[string]map[Effect]string{
	"admin": {
		EffectRead:  "mcp_Admin365_ListLicenseTools mcp_Admin365_SearchUserTools",
		EffectWrite: "mcp_Admin365_LicenseMgmtTools",
	},
	"admin365": {
		EffectRead: `GetCanInstallLOBAppsAndAgentsSettings GetCanInstallMicrosoftAppsAndAgentsSettings
			GetCanInstallThirdPartyAppsAndAgentsSettings GetCopilotAdminSettings GetCopilotReadiness
			GetWhoCanAccessAgentsSettings GetWhoCanShareAgentsOrgWideSettings`,
		EffectWrite: `BulkAddUsers UpdateCanInstallLOBAppsAndAgentsSettings UpdateCanInstallMicrosoftAppsAndAgentsSettings
			UpdateCanInstallThirdPartyAppsAndAgentsSettings UpdateCopilotAdminSettings
			UpdateWhoCanAccessAgentsSettings UpdateWhoCanShareAgentsOrgWideSettings`,
	},
	"calendar": {
		EffectRead: `FindMeetingTimes GetOnlineMeetingAiInsights GetOnlineMeetingAttendanceReports
			GetOnlineMeetingTranscripts GetRooms GetUserDateAndTimeZoneSettings ListCalendarView ListEvents`,
		EffectWrite:       "AcceptEvent CreateEvent DeclineEvent ForwardEvent TentativelyAcceptEvent UpdateEvent",
		EffectDestructive: "CancelEvent DeleteEventById",
	},
	"copilot":  {EffectRead: "copilot_chat"},
	"dasearch": {EffectRead: "M365_Copilot_Get_Available_Agents"},
	"excel": {
		EffectRead:  "GetDocumentContent",
		EffectWrite: "CreateComment CreateWorkbook ReplyToComment",
	},
	"knowledge": {
		EffectRead:        "query_federated_knowledge retrieve_federated_knowledge",
		EffectWrite:       "configure_federated_knowledge ingest_federated_knowledge",
		EffectDestructive: "delete_federated_knowledge",
	},
	"mail": {
		EffectRead: "DownloadAttachment GetAttachments GetMessage SearchMessages SearchMessagesQueryParameters",
		EffectWrite: `AddDraftAttachments CreateDraftMessage FlagEmail ForwardMessage ForwardMessageWithFullThread
			ReplyAllToMessage ReplyAllWithFullThread ReplyToMessage ReplyWithFullThread SendDraftMessage
			SendEmailWithAttachments UpdateDraft UpdateMessage UploadAttachment UploadLargeAttachment`,
		EffectDestructive: "DeleteAttachment DeleteMessage",
	},
	"me":    {EffectRead: "GetDirectReportsDetails GetManagerDetails GetMultipleUsersDetails GetMyDetails GetUserDetails"},
	"nlweb": {EffectRead: "ask list_sites who"},
	"onedrive-remote": {
		EffectRead: `checkOperationStatusInMyOnedrive findFileOrFolderInMyDrive getFileOrFolderMetadataByUrl
			getFileOrFolderMetadataInMyOnedrive getFolderChildrenInMyOnedrive getOnedrive getSensitivityLabels
			readSmallBinaryFileFromMyOnedrive readSmallTextFileFromMyOnedrive`,
		EffectWrite: `copyFileOrFolderInMyOnedrive createFolderInMyOnedrive createSmallBinaryFileInMyOnedrive
			createSmallTextFileInMyOnedrive moveFileOrFolderInMyOnedrive moveSmallFileInMyOnedrive
			renameFileOrFolderInMyOnedrive setSensitivityLabelOnFileInMyOnedrive shareFileOrFolderInMyOnedrive`,
		EffectDestructive: "deleteFileOrFolderInMyOnedrive",
	},
	"planner": {
		EffectRead:  "GetGoal GetPlan GetTask GetUserGroups QueryGoalsInPlan QueryPlans QueryTasksInPlan",
		EffectWrite: "CreateGoal CreatePlan CreateTask UpdateGoal UpdatePlan UpdateTask",
	},
	"sharepoint": {
		EffectRead: `checkOperationStatus findFileOrFolder findSite getDefaultDocumentLibraryInSite
			getFileOrFolderMetadata getFileOrFolderMetadataByUrl getFolderChildren getForThrottlingTesting
			getSensitivityLabels listDocumentLibrariesInSite readSmallBinaryFile readSmallTextFile`,
		EffectWrite: `copyFileOrFolder createFolder createSmallBinaryFile createSmallTextFile moveFileOrFolder
			renameFileOrFolder setSensitivityLabelOnFile shareFileOrFolder uploadFileFromUrl`,
		EffectDestructive: "deleteFileOrFolder",
	},
	"sp-lists": {
		EffectRead:        "getSiteByPath listListColumns listListItems listLists listSubsites searchSitesByName",
		EffectWrite:       "createList createListColumn createListItem editListColumn updateListItem",
		EffectDestructive: "deleteListColumn deleteListItem",
	},
	"sp-remote": {
		EffectRead: `checkOperationStatus findFileOrFolder findSite getDefaultDocumentLibraryInSite
			getFileOrFolderMetadata getFileOrFolderMetadataByUrl getFolderChildren getListItem
			getSensitivityLabels getSiteByPath listColumns listDocumentLibrariesInSite listListItems listLists
			listSubsites readSmallBinaryFile readSmallTextFile`,
		EffectWrite: `copyFileOrFolder createColumn createFolder createList createListItem createSmallBinaryFile
			createSmallTextFile moveFileOrFolder renameFileOrFolder sendInviteForList setSensitivityLabelOnFile
			shareFileOrFolder updateColumn updateListItem uploadFileFromUrl`,
		EffectDestructive: "deleteColumn deleteFileOrFolder deleteList deleteListItem",
	},
	"teams": {
		EffectRead: `GetChannel GetChat GetChatMessage GetRichMessageFormats GetTeam GetUserPresence ListChannelFiles
			ListChannelMembers ListChannelMessageReplies ListChannelMessages ListChannels ListChatMembers
			ListChatMessages ListChats ListTeamMembers ListTeams SearchTeamMessagesQueryParameters
			SearchTeamsMessages`,
		EffectWrite: `AddChannelMember AddChatMember CreateChannel CreateChat ReplyToChannelMessage SendFileToChannel
			SendFileToChat SendFileToUser SendMessageToChannel SendMessageToChat SendMessageToSelf
			SendMessageToUser UpdateChannel UpdateChannelMember UpdateChat UpdateChatMessage`,
		EffectDestructive: "DeleteChat DeleteChatMessage",
	},
	"triggers": {
		EffectRead: `evaluate_event_triggers get_event_type_schema get_trigger_definition list_event_types
			list_trigger_definitions validate_trigger`,
		EffectWrite:       "create_trigger_definition update_trigger_definition",
		EffectDestructive: "delete_trigger_definition",
	},
	"w365": {
		EffectRead:  "mcp_W365ComputerUse_GetSessionDetails",
		EffectWrite: "mcp_W365ComputerUse_EndSession mcp_W365ComputerUse_StartSession",
	},
	"websearch": {EffectRead: "SearchWeb"},
	"word": {
		EffectRead:  "GetDocumentContent",
		EffectWrite: "AddComment CreateDocument ReplyToComment",
	},
	"workiq": {
		EffectRead:        "ask call_function discover fetch fetch_blob get_schema list_agents retrieve search_paths",
		EffectWrite:       "create_entity do_action update_entity",
		EffectDestructive: "delete_entity",
	},
}

// EffectOf returns the effect of calling a tool with args. It is the same for
// a command and for a raw 'api call' of the tool the command uses.
func EffectOf(service config.Service, tool string, args object) Effect {
	// Tools whose effect depends on what they are asked to do.
	switch tool {
	case "mcp_Admin365_LicenseMgmtTools":
		if !isBlank(args["removeLicenses"]) {
			return EffectDestructive
		}
	case "setSensitivityLabelOnFile", "setSensitivityLabelOnFileInMyOnedrive":
		if isBlank(args["sensitivityLabelId"]) {
			return EffectDestructive // an empty label ID removes the label
		}
	}
	for effect, tools := range toolEffects[service.Name] {
		if slices.Contains(strings.Fields(tools), tool) {
			return effect
		}
	}
	return EffectUnknown
}

// isBlank reports whether a JSON argument is missing, null, or empty.
func isBlank(v any) bool {
	switch v := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(v) == ""
	case []any:
		return len(v) == 0
	case object:
		return len(v) == 0
	default:
		return false
	}
}
