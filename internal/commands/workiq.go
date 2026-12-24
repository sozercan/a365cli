package commands

import (
	"cmp"
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/mcp"
	"github.com/sozercan/a365cli/internal/output"
)

// WorkIQCmd groups Work IQ subcommands: Microsoft 365 Copilot (chat, retrieve,
// agents), generic entity operations on Microsoft Graph paths, and runtime
// schema discovery.
type WorkIQCmd struct {
	Chat     WorkIQChatCmd     `cmd:"" help:"Chat with Microsoft 365 Copilot (or an agent), or start an interactive prompt"`
	Retrieve WorkIQRetrieveCmd `cmd:"" help:"Retrieve grounding content with citations from Microsoft 365"`
	Agents   Tool[struct{}]    `cmd:"" help:"List agents available to ask" tool:"list_agents" summary:"list agents"`
	Fetch    Tool[struct {
		Paths []string `arg:"" help:"Relative Graph paths, e.g. /me/messages" json:"entityUrls"`
		Query NonEmpty `help:"Natural-language intent; enables untrusted-content sanitization of mail and events" json:"query,omitempty"`
	}] `cmd:"" help:"Read one or more entities by Graph path" tool:"fetch" summary:"fetch"`
	Download WorkIQDownloadCmd `cmd:"" help:"Download binary content by Graph path"`
	Create   Tool[struct {
		ParentPath string   `arg:"" help:"Collection path, e.g. /me/events" json:"parentUrl" preview:"path"`
		Body       jsonText `arg:"" help:"Entity JSON" json:"jsonBody" preview:"bodyLength,len"`
	}] `cmd:"" help:"Create an entity in a collection" tool:"create_entity" summary:"create an entity in {parentUrl}" done:"Created"`
	Update Tool[struct {
		Path string   `arg:"" help:"Entity path, e.g. /me/messages/{id}" json:"entityUrl" preview:"path"`
		Body jsonText `arg:"" help:"Fields to change, as JSON" json:"jsonBody" preview:"bodyLength,len"`
		ETag ifMatch  `name:"etag" help:"Only update if the entity still has this @odata.etag" json:"headers,omitzero" placeholder:"NON-EMPTY"`
	}] `cmd:"" help:"Update an entity" tool:"update_entity" summary:"update {entityUrl}" done:"Updated"`
	Delete Tool[struct {
		Path string  `arg:"" help:"Entity path, e.g. /me/messages/{id}" json:"entityUrl" preview:"path"`
		ETag ifMatch `name:"etag" help:"Only delete if the entity still has this @odata.etag" json:"headers,omitzero" placeholder:"NON-EMPTY"`
	}] `cmd:"" help:"Delete an entity" tool:"delete_entity" summary:"delete {entityUrl}" done:"Deleted"`
	Action Tool[workIQAction] `cmd:"" help:"Run a side-effect action (send mail, copy, move)" tool:"do_action" summary:"run action {actionUrl}" done:"Action completed"`
	Call   Tool[struct {
		Path string   `arg:"" help:"Function path, e.g. /me/calendarView?startDateTime=...&endDateTime=..." json:"functionUrl"`
		Body jsonText `arg:"" optional:"" help:"Function body JSON" json:"jsonBody,omitempty"`
	}] `cmd:"" help:"Call a read function (calendarView, search, delta)" tool:"call_function" summary:"call function"`
	Paths Tool[struct {
		Query string `arg:"" help:"What you want to do or a path prefix, e.g. 'reply to email' or /me/people" json:"query"`
	}] `cmd:"" help:"Find API paths for a resource or task" tool:"search_paths" summary:"search paths"`
	Schema Tool[struct {
		Path   string `arg:"" help:"API path, e.g. /me/messages" json:"path"`
		Type   string `help:"Operation type: fetch, create, update, action, or function" json:"operationType" enum:"fetch,create,update,action,function" default:"fetch"`
		Format string `help:"Output format: cddl (server default), jsonschema, or typescript" json:"format,omitempty" enum:"cddl,jsonschema,typescript," default:""`
	}] `cmd:"" help:"Get the schema for an API path" tool:"get_schema" summary:"get schema"`
	Discover Tool[artifactSearch] `cmd:"" help:"Find agent skills, plugins, and MCP servers for a task" tool:"discover" summary:"find artifacts"`
}

// ifMatch is an ETag, sent as the header that Work IQ forwards.
type ifMatch struct {
	ETag NonEmpty `json:"If-Match"`
}

// UnmarshalText reads the ETag from the command line.
func (m *ifMatch) UnmarshalText(text []byte) error { return m.ETag.UnmarshalText(text) }

type workIQAction struct {
	Path string   `arg:"" help:"Action path, e.g. /me/messages/{id}/send" json:"actionUrl" preview:"path"`
	Body jsonText `arg:"" optional:"" help:"Action body JSON" json:"jsonBody" preview:"bodyLength,len"`
}

func (a *workIQAction) prepare(op *Operation) error {
	if a.Body == "" {
		op.Args["jsonBody"] = "{}" // required even for body-less actions such as /move
	}
	return nil
}

// artifactSearch finds agent artifacts (skills, plugins, MCP server cards,
// agent instructions) that fit a task.
type artifactSearch struct {
	Intent string   `arg:"" help:"What you want to accomplish" json:"intent"`
	Max    int      `help:"Maximum results (1-20)" json:"top" default:"10"`
	Types  []string `name:"type" help:"Artifact media type filter (repeatable), e.g. application/mcp-server-card+json" json:"types,omitempty"`
}

func (s *artifactSearch) prepare(*Operation) error {
	if s.Max < 1 || s.Max > 20 {
		return errors.New("--max must be between 1 and 20")
	}
	return nil
}

// --- Copilot tools ---

// WorkIQChatCmd chats with Microsoft 365 Copilot through Work IQ's ask tool.
type WorkIQChatCmd struct {
	Message        string   `arg:"" help:"Question to ask" json:"-" optional:""`
	ConversationID NonEmpty `name:"conversation-id" help:"Conversation ID for follow-up questions" json:"-" optional:""`
	Agent          NonEmpty `help:"Agent name or ID to route questions to (see agents)" json:"agentId,omitempty" optional:""`
	FileURLs       []string `name:"file-url" help:"OneDrive or SharePoint file URL to use as context (repeatable)" json:"fileUrls,omitempty" optional:""`
	TimeZone       NonEmpty `name:"timezone" help:"IANA time zone for times in answers (default: this machine's time zone)" json:"timeZone,omitempty" optional:""`
}

func (c *WorkIQChatCmd) Run(ctx *Context) error {
	if err := ctx.checkQuestion(config.WorkIQ, c.Message); err != nil {
		return err
	}
	if err := resolveWorkIQAgent(ctx, &c.Agent); err != nil {
		return err
	}
	c.TimeZone = cmp.Or(c.TimeZone, localTimeZone())
	return ctx.Chat(assistant{
		ask:         Operation{Service: config.WorkIQ, Tool: "ask", Summary: "chat", Args: argsOf(c)},
		questionArg: "question",
		isTransient: isServerError,
		parse:       parseWorkIQReply,
	}, c.Message, c.ConversationID)
}

// isServerError matches how Work IQ intermittently fails: "Unable to read
// response from downstream server".
func isServerError(err error) bool {
	httpErr, ok := errors.AsType[*mcp.HTTPStatusError](err)
	return ok && httpErr.StatusCode >= 500
}

// parseWorkIQReply reads an answer. What it leaves out says nothing more to
// people: the conversation ID is carried between turns, and the answer already
// links its citations inline.
func parseWorkIQReply(data object) chatReply {
	reply := chatReply{extra: maps.Clone(data)}
	reply.text, _ = data["answer"].(string)
	reply.conversationID, _ = data["conversationId"].(string)
	for _, key := range []string{"answer", "conversationId", "sensitivityLabel", "application/vnd.ms-workiq.reference"} {
		delete(reply.extra, key)
	}
	return reply
}

// defaultAgentID is the built-in Microsoft 365 Copilot agent.
const defaultAgentID = "bizchat-as-gpt-scenario"

// resolveWorkIQAgent replaces an agent's name, if one was given, by the ID that
// Work IQ expects. The default agent needs no lookup.
func resolveWorkIQAgent(ctx *Context, query *NonEmpty) error {
	if *query == "" || *query == defaultAgentID {
		return nil
	}
	data, err := ctx.Do(Operation{Service: config.WorkIQ, Tool: "list_agents", Summary: "list agents"})
	if err != nil {
		return fmt.Errorf("resolve agent %q: %w", *query, err)
	}
	agents := catalog{list: "a365 workiq agents"}
	for _, row := range output.PageOf(data, "agents").Rows {
		id, _ := row["agentId"].(string)
		name, _ := row["name"].(string)
		if id = strings.TrimSpace(id); id != "" {
			agents.agents = append(agents.agents, agent{ID: id, Name: strings.TrimSpace(name)})
		}
	}
	id, err := agents.find(string(*query))
	*query = NonEmpty(id)
	return err
}

// localTimeZone returns this machine's IANA time zone, from $TZ or the
// /etc/localtime link, or "" (the server then answers in UTC) when it cannot
// be determined, as on Windows.
func localTimeZone() NonEmpty {
	name := strings.TrimPrefix(os.Getenv("TZ"), ":")
	if name == "" {
		target, _ := os.Readlink("/etc/localtime")
		_, name, _ = strings.Cut(target, "zoneinfo/")
	}
	if _, err := time.LoadLocation(name); err != nil || name == "Local" {
		return ""
	}
	return NonEmpty(name)
}

type WorkIQRetrieveCmd struct {
	Query    string   `arg:"" help:"What to search for" json:"query"`
	Agent    NonEmpty `help:"Agent name or ID to retrieve with (see agents)" json:"agentId,omitempty" optional:""`
	Strategy string   `help:"grounding (default; M365 index only) or copilot (adds connectors, Dataverse, and external sources)" json:"strategy,omitempty" enum:"grounding,copilot," default:""`
	Sources  []string `name:"source" help:"Limit to sources: People, Meetings, OneDriveAndSharePoint, Email, TeamsMessages, GraphConnectors, Dataverse (repeatable)" json:"-" enum:"People,Meetings,OneDriveAndSharePoint,Email,TeamsMessages,GraphConnectors,Dataverse" optional:""`
	TimeZone NonEmpty `name:"timezone" help:"IANA time zone for dates in the results (default: this machine's time zone)" json:"timeZone,omitempty" optional:""`
}

func (c *WorkIQRetrieveCmd) Run(ctx *Context) error {
	if err := resolveWorkIQAgent(ctx, &c.Agent); err != nil {
		return err
	}
	args, err := c.args()
	if err != nil {
		return err
	}
	data, err := ctx.Do(Operation{Service: config.WorkIQ, Tool: "retrieve", Summary: "retrieve", Args: args})
	if err != nil {
		return err
	}
	// The authoritative payload is nested under a media-type key.
	if inner, ok := data["application/vnd.ms-workiq.retrieval"].(object); ok {
		data = inner
	}
	return ctx.Output.PrintItem(data)
}

// args enforces the server's documented constraints: a source list can't
// target a non-default agent, and the GraphConnectors and Dataverse sources
// need the copilot strategy (the server default, grounding, rejects them),
// which is chosen when none is given.
func (c WorkIQRetrieveCmd) args() (object, error) {
	c.TimeZone = cmp.Or(c.TimeZone, localTimeZone())
	if len(c.Sources) == 0 {
		return argsOf(c), nil
	}
	if c.Agent != "" && c.Agent != defaultAgentID {
		return nil, errors.New("--source cannot be combined with a non-default --agent")
	}
	external := slices.IndexFunc(c.Sources, func(s string) bool { return s == "GraphConnectors" || s == "Dataverse" })
	if external >= 0 && c.Strategy == "grounding" {
		return nil, fmt.Errorf("--source %s needs --strategy copilot", c.Sources[external])
	}
	if external >= 0 {
		c.Strategy = "copilot"
	}
	var capabilities []any
	for _, source := range c.Sources {
		capabilities = append(capabilities, object{"name": source})
	}
	args := argsOf(c)
	args["capabilities"] = capabilities
	return args, nil
}

type WorkIQDownloadCmd struct {
	Path   string   `arg:"" help:"Relative path to binary content, e.g. /me/drive/items/{id}/content" json:"path"`
	Format NonEmpty `help:"Convert on download, e.g. pdf (drive content only)" json:"format,omitempty" optional:""`
	Out    string   `help:"Write the decoded bytes to this file instead of printing base64" json:"-" optional:"" type:"path"`
}

func (c *WorkIQDownloadCmd) Run(ctx *Context) error {
	data, err := ctx.Do(Operation{Service: config.WorkIQ, Tool: "fetch_blob", Summary: "fetch blob", Args: argsOf(c)})
	if err != nil {
		return err
	}
	if c.Out == "" {
		return ctx.Output.PrintItem(data)
	}
	// Check the payload before touching the destination, so a malformed
	// response never truncates an existing file.
	encoded, ok := data["base64Content"].(string)
	if !ok {
		return fmt.Errorf("response has no base64Content; %s was not written", c.Out)
	}
	content, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return fmt.Errorf("decode content: %w", err)
	}
	if err := os.WriteFile(c.Out, content, 0o600); err != nil {
		return err
	}
	delete(data, "base64Content")
	data["savedTo"] = c.Out
	return ctx.Output.PrintItem(data)
}
