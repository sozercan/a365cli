package output

import (
	"slices"
	"strings"
)

// Table says how a list is shown: its name in JSON, and its columns otherwise.
type Table struct {
	Entity  string
	Columns []Column
}

// pageColumns binds stateful extractors without modifying the shared table.
func (t Table) pageColumns() []Column {
	columns := t.Columns
	cloned := false
	for i, col := range t.Columns {
		if col.perPage == nil {
			continue
		}
		if !cloned {
			columns = slices.Clone(t.Columns)
			cloned = true
		}
		columns[i].Extract = col.perPage()
	}
	return columns
}

type extractor func(row map[string]any) string

// Column defines a column for table/TSV output.
type Column struct {
	Header  string           // Display header, e.g. "DISPLAY NAME"
	Width   int              // Max chars for table display (0 = unlimited)
	Extract extractor        // Pull value from row
	perPage func() extractor // Set Extract for each page instead of sharing it
}

// A standalone call to Extract has no page to share state with.
func perPageColumn(header string, newExtract func() extractor) Column {
	return Column{
		Header:  header,
		Extract: func(row map[string]any) string { return newExtract()(row) },
		perPage: newExtract,
	}
}

// Tables are the lists that commands name in their table tag.
var Tables = map[string]Table{
	"teams": {"teams", []Column{
		{Header: "DISPLAY NAME", Width: 40, Extract: text("displayName")},
		{Header: "ID", Width: 36, Extract: text("id")},
		{Header: "DESCRIPTION", Width: 50, Extract: clip(50, text("description"))},
	}},
	"channels": {"channels", []Column{
		{Header: "DISPLAY NAME", Width: 35, Extract: text("displayName")},
		{Header: "ID", Width: 0, Extract: text("id")},
		{Header: "TYPE", Width: 10, Extract: text("membershipType")},
		{Header: "CREATED", Width: 10, Extract: date("createdDateTime")},
	}},
	"chats": {"chats", []Column{
		{Header: "TOPIC", Width: 35, Extract: chatTopic},
		{Header: "ID", Width: 0, Extract: text("id")},
		{Header: "TYPE", Width: 10, Extract: text("chatType")},
		{Header: "UPDATED", Width: 10, Extract: date("lastUpdatedDateTime")},
	}},
	"chat-messages": {"messages", []Column{
		{Header: "DATE", Width: 10, Extract: date("createdDateTime")},
		{Header: "FROM", Width: 20, Extract: clip(20, sender)},
		{Header: "CONTENT", Width: 80, Extract: func(row map[string]any) string { return htmlPreview(body(row), 80) }},
		{Header: "ID", Width: 0, Extract: text("id")},
	}},
	"message-hits": {"results", []Column{
		{Header: "DATE", Width: 10, Extract: date("createdDateTime")},
		{Header: "FROM", Width: 20, Extract: clip(20, sender)},
		{Header: "PREVIEW", Width: 60, Extract: func(row map[string]any) string {
			summary := getString(row, "summary")
			if summary == "" {
				summary = body(row)
			}
			return htmlPreview(summary, 60)
		}},
	}},
	"members": {"members", []Column{
		{Header: "DISPLAY NAME", Width: 30, Extract: text("displayName")},
		{Header: "EMAIL", Width: 35, Extract: text("email")},
		// A membership ID is longer than a GUID, and commands need all of it.
		{Header: "ID", Width: 0, Extract: text("id")},
		{Header: "ROLES", Width: 10, Extract: func(row map[string]any) string {
			roles, _ := row["roles"].([]any)
			var names []string
			for _, role := range roles {
				if name, ok := role.(string); ok {
					names = append(names, name)
				}
			}
			return strings.Join(names, ",")
		}},
	}},
	"mail": {"messages", []Column{
		{Header: "DATE", Width: 10, Extract: date("receivedDateTime")},
		{Header: "FROM", Width: 25, Extract: clip(25, person("from"))},
		{Header: "SUBJECT", Width: 50, Extract: clip(50, text("subject"))},
		{Header: "READ", Width: 4, Extract: func(row map[string]any) string {
			switch read, ok := row["isRead"]; {
			case !ok:
				return ""
			case read == true:
				return "yes"
			default:
				return "no"
			}
		}},
		{Header: "ID", Width: 0, Extract: text("id")},
	}},
	"events": {"events", []Column{
		perPageColumn("START", func() extractor { return make(eventZones).eventStart }),
		{Header: "SUBJECT", Width: 40, Extract: clip(40, text("subject"))},
		{Header: "ORGANIZER", Width: 25, Extract: clip(25, person("organizer"))},
		{Header: "ID", Width: 0, Extract: text("id")},
	}},
	"plans": {"plans", []Column{
		{Header: "TITLE", Width: 40, Extract: clip(40, text("title"))},
		{Header: "ID", Width: 36, Extract: text("id")},
		{Header: "CREATED", Width: 10, Extract: date("createdDateTime")},
	}},
	"tasks": {"tasks", []Column{
		{Header: "TITLE", Width: 40, Extract: clip(40, text("title"))},
		{Header: "ID", Width: 36, Extract: text("id")},
		{Header: "STATUS", Width: 12, Extract: taskStatus},
		{Header: "PRIORITY", Width: 8, Extract: taskPriority},
	}},
	"users":          {"users", userColumns},
	"direct-reports": {"directReports", userColumns},
}

// userColumns show people in the directory.
var userColumns = []Column{
	{Header: "DISPLAY NAME", Width: 30, Extract: text("displayName")},
	{Header: "UPN", Width: 35, Extract: text("userPrincipalName", "mail")},
	{Header: "JOB TITLE", Width: 25, Extract: clip(25, text("jobTitle"))},
	{Header: "ID", Width: 36, Extract: text("id")},
}

// The lists of commands that make more than one call.
var (
	CopilotAgents = Table{"agents", []Column{
		{Header: "NAME", Width: 32, Extract: clip(32, text("name"))},
		{Header: "SELECTOR", Width: 20, Extract: text("selector")},
		{Header: "STATUS", Width: 10, Extract: text("status")},
		{Header: "TITLE ID", Width: 0, Extract: text("titleId")},
	}}
	Servers = Table{"servers", []Column{
		{Header: "SERVICE", Width: 15, Extract: text("service")},
		{Header: "SERVER", Width: 0, Extract: text("server")},
	}}
	ProbedServers = Table{"servers", []Column{
		{Header: "SERVICE", Width: 15, Extract: text("service")},
		{Header: "SERVER", Width: 30, Extract: text("server")},
		{Header: "TOOLS", Width: 5, Extract: text("tools")},
		{Header: "STATUS", Width: 0, Extract: text("status")},
	}}
	DiscoveredServers = Table{"servers", []Column{
		{Header: "NAME", Width: 30, Extract: text("name")},
		{Header: "SERVICE", Width: 15, Extract: text("service")},
		{Header: "URL", Width: 60, Extract: text("url")},
		{Header: "SCOPE", Width: 30, Extract: text("scope")},
	}}
	Tools = Table{"tools", []Column{
		{Header: "TOOL", Width: 40, Extract: text("name")},
		{Header: "REQUIRED", Width: 30, Extract: text("required")},
		{Header: "DESCRIPTION", Width: 60, Extract: clip(60, text("description"))},
	}}
	SchemaChanges = Table{"changes", []Column{
		{Header: "SERVICE", Width: 15, Extract: text("service")},
		{Header: "TOOL", Width: 40, Extract: text("tool")},
		{Header: "CHANGE", Width: 11, Extract: text("change")},
		{Header: "DETAIL", Width: 0, Extract: text("detail")},
	}}
)
