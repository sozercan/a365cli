package commands

import (
	"reflect"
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
var toolEffects = map[string]struct{ read, write, destructive string }{
	"admin": {
		read:  "mcp_Admin365_ListLicenseTools mcp_Admin365_SearchUserTools",
		write: "mcp_Admin365_LicenseMgmtTools",
	},
	"admin365": {
		read: `GetCanInstallLOBAppsAndAgentsSettings GetCanInstallMicrosoftAppsAndAgentsSettings
			GetCanInstallThirdPartyAppsAndAgentsSettings GetCopilotAdminSettings GetCopilotReadiness
			GetWhoCanAccessAgentsSettings GetWhoCanShareAgentsOrgWideSettings`,
		write: `BulkAddUsers UpdateCanInstallLOBAppsAndAgentsSettings UpdateCanInstallMicrosoftAppsAndAgentsSettings
			UpdateCanInstallThirdPartyAppsAndAgentsSettings UpdateCopilotAdminSettings
			UpdateWhoCanAccessAgentsSettings UpdateWhoCanShareAgentsOrgWideSettings`,
	},
	"calendar": {
		read: `FindMeetingTimes GetOnlineMeetingAiInsights GetOnlineMeetingAttendanceReports
			GetOnlineMeetingTranscripts GetRooms GetUserDateAndTimeZoneSettings ListCalendarView ListEvents`,
		write:       "AcceptEvent CreateEvent DeclineEvent ForwardEvent TentativelyAcceptEvent UpdateEvent",
		destructive: "CancelEvent DeleteEventById",
	},
	"copilot":  {read: "copilot_chat"},
	"dasearch": {read: "M365_Copilot_Get_Available_Agents"},
	"excel": {
		read:  "GetDocumentContent",
		write: "CreateComment CreateWorkbook ReplyToComment",
	},
	"knowledge": {
		read:        "query_federated_knowledge retrieve_federated_knowledge",
		write:       "configure_federated_knowledge ingest_federated_knowledge",
		destructive: "delete_federated_knowledge",
	},
	"mail": {
		read: "DownloadAttachment GetAttachments GetMessage SearchMessages SearchMessagesQueryParameters",
		write: `AddDraftAttachments CreateDraftMessage FlagEmail ForwardMessage ForwardMessageWithFullThread
			ReplyAllToMessage ReplyAllWithFullThread ReplyToMessage ReplyWithFullThread SendDraftMessage
			SendEmailWithAttachments UpdateDraft UpdateMessage UploadAttachment UploadLargeAttachment`,
		destructive: "DeleteAttachment DeleteMessage",
	},
	"me":    {read: "GetDirectReportsDetails GetManagerDetails GetMultipleUsersDetails GetMyDetails GetUserDetails"},
	"nlweb": {read: "ask list_sites who"},
	"onedrive-remote": {
		read: `checkOperationStatusInMyOnedrive findFileOrFolderInMyDrive getFileOrFolderMetadataByUrl
			getFileOrFolderMetadataInMyOnedrive getFolderChildrenInMyOnedrive getOnedrive getSensitivityLabels
			readSmallBinaryFileFromMyOnedrive readSmallTextFileFromMyOnedrive`,
		write: `copyFileOrFolderInMyOnedrive createFolderInMyOnedrive createSmallBinaryFileInMyOnedrive
			createSmallTextFileInMyOnedrive moveFileOrFolderInMyOnedrive moveSmallFileInMyOnedrive
			renameFileOrFolderInMyOnedrive setSensitivityLabelOnFileInMyOnedrive shareFileOrFolderInMyOnedrive`,
		destructive: "deleteFileOrFolderInMyOnedrive",
	},
	"planner": {
		read:  "GetGoal GetPlan GetTask GetUserGroups QueryGoalsInPlan QueryPlans QueryTasksInPlan",
		write: "CreateGoal CreatePlan CreateTask UpdateGoal UpdatePlan UpdateTask",
	},
	"sharepoint": {
		read: `checkOperationStatus findFileOrFolder findSite getDefaultDocumentLibraryInSite
			getFileOrFolderMetadata getFileOrFolderMetadataByUrl getFolderChildren getForThrottlingTesting
			getSensitivityLabels listDocumentLibrariesInSite readSmallBinaryFile readSmallTextFile`,
		write: `copyFileOrFolder createFolder createSmallBinaryFile createSmallTextFile moveFileOrFolder
			renameFileOrFolder setSensitivityLabelOnFile shareFileOrFolder uploadFileFromUrl`,
		destructive: "deleteFileOrFolder",
	},
	"sp-lists": {
		read:        "getSiteByPath listListColumns listListItems listLists listSubsites searchSitesByName",
		write:       "createList createListColumn createListItem editListColumn updateListItem",
		destructive: "deleteListColumn deleteListItem",
	},
	"sp-remote": {
		read: `checkOperationStatus findFileOrFolder findSite getDefaultDocumentLibraryInSite
			getFileOrFolderMetadata getFileOrFolderMetadataByUrl getFolderChildren getListItem
			getSensitivityLabels getSiteByPath listColumns listDocumentLibrariesInSite listListItems listLists
			listSubsites readSmallBinaryFile readSmallTextFile`,
		write: `copyFileOrFolder createColumn createFolder createList createListItem createSmallBinaryFile
			createSmallTextFile moveFileOrFolder renameFileOrFolder sendInviteForList setSensitivityLabelOnFile
			shareFileOrFolder updateColumn updateListItem uploadFileFromUrl`,
		destructive: "deleteColumn deleteFileOrFolder deleteList deleteListItem",
	},
	"teams": {
		read: `GetChannel GetChat GetChatMessage GetRichMessageFormats GetTeam GetUserPresence ListChannelFiles
			ListChannelMembers ListChannelMessageReplies ListChannelMessages ListChannels ListChatMembers
			ListChatMessages ListChats ListTeamMembers ListTeams SearchTeamMessagesQueryParameters
			SearchTeamsMessages`,
		write: `AddChannelMember AddChatMember CreateChannel CreateChat ReplyToChannelMessage SendFileToChannel
			SendFileToChat SendFileToUser SendMessageToChannel SendMessageToChat SendMessageToSelf
			SendMessageToUser UpdateChannel UpdateChannelMember UpdateChat UpdateChatMessage`,
		destructive: "DeleteChat DeleteChatMessage",
	},
	"triggers": {
		read: `evaluate_event_triggers get_event_type_schema get_trigger_definition list_event_types
			list_trigger_definitions validate_trigger`,
		write:       "create_trigger_definition update_trigger_definition",
		destructive: "delete_trigger_definition",
	},
	"w365": {
		read:  "mcp_W365ComputerUse_GetSessionDetails",
		write: "mcp_W365ComputerUse_EndSession mcp_W365ComputerUse_StartSession",
	},
	"websearch": {read: "SearchWeb"},
	"word": {
		read:  "GetDocumentContent",
		write: "AddComment CreateDocument ReplyToComment",
	},
	"workiq": {
		read:        "ask call_function discover fetch fetch_blob get_schema list_agents retrieve search_paths",
		write:       "create_entity do_action update_entity",
		destructive: "delete_entity",
	},
}

// EffectOf returns the effect of calling a tool with args. It is the same for
// a command and for a raw 'api call' of the tool the command uses.
func EffectOf(service config.Service, tool string, args map[string]any) Effect {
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

	known := toolEffects[service.Name]
	for _, class := range []struct {
		tools  string
		effect Effect
	}{
		{known.read, EffectRead},
		{known.write, EffectWrite},
		{known.destructive, EffectDestructive},
	} {
		for name := range strings.FieldsSeq(class.tools) {
			if name == tool {
				return class.effect
			}
		}
	}
	return EffectUnknown
}

// isBlank reports whether an argument is missing, null, or empty.
func isBlank(v any) bool {
	if v == nil {
		return true
	}
	switch rv := reflect.ValueOf(v); rv.Kind() {
	case reflect.String:
		return strings.TrimSpace(rv.String()) == ""
	case reflect.Slice, reflect.Map:
		return rv.Len() == 0
	}
	return false
}
