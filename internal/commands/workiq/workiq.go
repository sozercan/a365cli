// Package workiq wraps the Work IQ MCP server: Microsoft 365 Copilot
// (chat, retrieve, agents), generic entity operations on Microsoft Graph
// paths, and runtime schema discovery.
package workiq

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/mcp"
	"github.com/sozercan/a365cli/internal/output"
)

func workIQEndpoint() string {
	return config.Endpoint("workiq")
}

// WorkIQCmd groups Work IQ subcommands.
type WorkIQCmd struct {
	Chat     ChatCmd     `cmd:"" help:"Chat with Microsoft 365 Copilot (or an agent), or start an interactive prompt"`
	Retrieve RetrieveCmd `cmd:"" help:"Retrieve grounding content with citations from Microsoft 365"`
	Agents   AgentsCmd   `cmd:"" help:"List agents available to ask"`
	Fetch    FetchCmd    `cmd:"" help:"Read one or more entities by Graph path"`
	Download DownloadCmd `cmd:"" help:"Download binary content by Graph path"`
	Create   CreateCmd   `cmd:"" help:"Create an entity in a collection"`
	Update   UpdateCmd   `cmd:"" help:"Update an entity"`
	Delete   DeleteCmd   `cmd:"" help:"Delete an entity"`
	Action   ActionCmd   `cmd:"" help:"Run a side-effect action (send mail, copy, move)"`
	Call     CallCmd     `cmd:"" help:"Call a read function (calendarView, search, delta)"`
	Paths    PathsCmd    `cmd:"" help:"Find API paths for a resource or task"`
	Schema   SchemaCmd   `cmd:"" help:"Get the schema for an API path"`
	Discover DiscoverCmd `cmd:"" help:"Find agent skills, plugins, and MCP servers for a task"`
}

// etagHeaders returns the If-Match header Work IQ forwards for optimistic
// concurrency, or nil when no ETag is given.
func etagHeaders(etag string) map[string]any {
	if etag == "" {
		return nil
	}
	return map[string]any{"If-Match": etag}
}

// jsonBody validates a JSON argument and returns it in the JSON-encoded
// string form Work IQ's jsonBody parameters require.
func jsonBody(raw string) (string, error) {
	if !json.Valid([]byte(raw)) {
		return "", fmt.Errorf("body is not valid JSON")
	}
	return raw, nil
}

// --- Copilot tools ---

// ChatCmd chats with Microsoft 365 Copilot through Work IQ's ask tool: one
// question when a message is given, otherwise an interactive prompt.
type ChatCmd struct {
	Message        string   `arg:"" help:"Question to ask" optional:""`
	ConversationID string   `name:"conversation-id" help:"Conversation ID for follow-up questions" optional:""`
	Agent          string   `help:"Agent name or ID to route questions to (see agents)" optional:""`
	FileURLs       []string `name:"file-url" help:"OneDrive or SharePoint file URL to use as context (repeatable)" optional:""`
	TimeZone       string   `name:"timezone" help:"IANA time zone for times in answers (default: this machine's time zone)" optional:""`
}

// chatRetryDelay is how long chat waits before resending a question the
// server failed with a 5xx error.
var chatRetryDelay = time.Second

func (c *ChatCmd) Run(ctx *commands.Context) error {
	question := strings.TrimSpace(c.Message)
	if question == "" && !ctx.CanPrompt() {
		return fmt.Errorf("question required in non-interactive mode")
	}
	if c.Agent != "" {
		id, err := resolveAgent(ctx, c.Agent)
		if err != nil {
			return err
		}
		c.Agent = id
	}
	if c.TimeZone == "" {
		c.TimeZone = localTimeZone()
	}
	if question != "" {
		data, _, err := c.ask(ctx, question, c.ConversationID)
		if err != nil {
			return err
		}
		return printChatResponse(ctx, data)
	}
	return commands.RunChatLoop(os.Stdin, os.Stderr, c.ConversationID,
		func(question, conversationID string) (map[string]any, string, error) {
			return c.ask(ctx, question, conversationID)
		},
		func(data map[string]any) error { return printChatResponse(ctx, data) })
}

// ask sends one question and returns the response and its conversation ID.
// A 5xx failure is retried once: asking has no side effects, and Work IQ
// intermittently fails with "Unable to read response from downstream server".
func (c *ChatCmd) ask(ctx *commands.Context, question, conversationID string) (map[string]any, string, error) {
	stopSpinner := commands.StartSpinner(ctx)
	defer stopSpinner()

	args := map[string]any{"question": question}
	if c.Agent != "" {
		args["agentId"] = c.Agent
	}
	if conversationID != "" {
		args["conversationId"] = conversationID
	}
	if len(c.FileURLs) > 0 {
		args["fileUrls"] = c.FileURLs
	}
	if c.TimeZone != "" {
		args["timeZone"] = c.TimeZone
	}
	data, err := ctx.CallToolData(workIQEndpoint(), "ask", "chat", args)
	var httpErr *mcp.HTTPStatusError
	if errors.As(err, &httpErr) && httpErr.StatusCode >= 500 {
		if ctx.Verbose {
			fmt.Fprintf(os.Stderr, "--- Work IQ returned HTTP %d; retrying after %v\n", httpErr.StatusCode, chatRetryDelay)
		}
		select {
		case <-ctx.Ctx.Done():
			return nil, "", ctx.Ctx.Err()
		case <-time.After(chatRetryDelay):
		}
		data, err = ctx.CallToolData(workIQEndpoint(), "ask", "chat", args)
	}
	if err != nil {
		return nil, "", err
	}
	nextConversationID, _ := data["conversationId"].(string)
	return data, nextConversationID, nil
}

// resolveAgent maps an agent name or ID to the ID Work IQ expects: an exact
// ID, then a case-insensitive name, then a unique case-insensitive name prefix.
func resolveAgent(ctx *commands.Context, query string) (string, error) {
	data, err := ctx.CallToolData(workIQEndpoint(), "list_agents", "list agents", map[string]any{})
	if err != nil {
		return "", fmt.Errorf("resolve agent %q: %w", query, err)
	}
	return matchAgent(output.ToRows(data, "items"), query)
}

func matchAgent(rows []map[string]any, query string) (string, error) {
	query = strings.TrimSpace(query)
	type agent struct{ id, name string }
	agents := make([]agent, 0, len(rows))
	for _, row := range rows {
		id, _ := row["agentId"].(string)
		name, _ := row["name"].(string)
		if id = strings.TrimSpace(id); id != "" {
			agents = append(agents, agent{id, strings.TrimSpace(name)})
		}
	}
	for _, a := range agents {
		if a.id == query {
			return a.id, nil
		}
	}
	lower := strings.ToLower(query)
	for _, prefix := range []bool{false, true} {
		var matches []agent
		for _, a := range agents {
			name := strings.ToLower(a.name)
			if name == lower || (prefix && strings.HasPrefix(name, lower)) {
				matches = append(matches, a)
			}
		}
		switch {
		case len(matches) == 1:
			return matches[0].id, nil
		case len(matches) > 1:
			names := make([]string, len(matches))
			for i, a := range matches {
				names[i] = fmt.Sprintf("%s (%s)", a.name, a.id)
			}
			return "", fmt.Errorf("agent %q is ambiguous: %s; pass an agent ID", query, strings.Join(names, ", "))
		}
	}
	names := make([]string, len(agents))
	for i, a := range agents {
		names[i] = a.name
	}
	sort.Strings(names)
	return "", fmt.Errorf("unknown agent %q; available: %s (see 'a365 workiq agents')", query, strings.Join(names, ", "))
}

// localTimeZone returns this machine's IANA time zone, from $TZ or the
// /etc/localtime link, or "" (the server then answers in UTC) when it cannot
// be determined, as on Windows.
func localTimeZone() string {
	name := strings.TrimPrefix(os.Getenv("TZ"), ":")
	if name == "" {
		target, err := os.Readlink("/etc/localtime")
		if err != nil {
			return ""
		}
		_, name, _ = strings.Cut(target, "zoneinfo/")
	}
	if name == "" || name == "Local" || strings.HasPrefix(name, "/") {
		return ""
	}
	if _, err := time.LoadLocation(name); err != nil {
		return ""
	}
	return name
}

// chatBookkeepingKeys are response fields the human view leaves out: the
// conversation ID (carried between turns), the sensitivity label, and the
// reference map (the answer already links its citations inline).
var chatBookkeepingKeys = []string{"answer", "conversationId", "sensitivityLabel", "application/vnd.ms-workiq.reference"}

// printChatResponse prints the full payload as JSON, otherwise the answer
// followed by any fields the human view does not already account for.
func printChatResponse(ctx *commands.Context, data map[string]any) error {
	answer, _ := data["answer"].(string)
	if ctx.Output.Format == output.FormatJSON || strings.TrimSpace(answer) == "" {
		return ctx.Output.PrintItem(data)
	}
	ctx.PrintChatAnswer("Copilot", answer)
	meta := make(map[string]any, len(data))
	for k, v := range data {
		meta[k] = v
	}
	for _, k := range chatBookkeepingKeys {
		delete(meta, k)
	}
	if len(meta) > 0 {
		fmt.Fprintln(ctx.Output.Writer)
		output.RenderKeyValue(ctx.Output.Writer, meta)
	}
	return nil
}

// RetrieveCmd retrieves grounding content.
type RetrieveCmd struct {
	Query    string   `arg:"" help:"What to search for"`
	Agent    string   `help:"Agent ID to retrieve with" optional:""`
	Strategy string   `help:"grounding (default; M365 index only) or copilot (adds connectors, Dataverse, and external sources)" enum:"grounding,copilot," default:""`
	Sources  []string `name:"source" help:"Limit to sources: People, Meetings, OneDriveAndSharePoint, Email, TeamsMessages, GraphConnectors, Dataverse (repeatable)" enum:"People,Meetings,OneDriveAndSharePoint,Email,TeamsMessages,GraphConnectors,Dataverse" optional:""`
	TimeZone string   `name:"timezone" help:"IANA time zone for dates in the results (default: this machine's time zone)" optional:""`
}

// defaultAgentID is the built-in Microsoft 365 Copilot agent.
const defaultAgentID = "bizchat-as-gpt-scenario"

// retrieveArgs builds retrieve's arguments, enforcing the server's documented
// constraints: a source list can't target a non-default agent, and the
// GraphConnectors and Dataverse sources need the copilot strategy (the server
// default, grounding, rejects them), which is chosen when none is given.
func retrieveArgs(c RetrieveCmd) (map[string]any, error) {
	args := map[string]any{"query": c.Query}
	if c.Agent != "" {
		args["agentId"] = c.Agent
	}
	if c.TimeZone == "" {
		c.TimeZone = localTimeZone()
	}
	if c.TimeZone != "" {
		args["timeZone"] = c.TimeZone
	}
	strategy := c.Strategy
	if len(c.Sources) > 0 {
		if c.Agent != "" && c.Agent != defaultAgentID {
			return nil, fmt.Errorf("--source cannot be combined with a non-default --agent")
		}
		caps := make([]map[string]any, 0, len(c.Sources))
		for _, s := range c.Sources {
			if s == "GraphConnectors" || s == "Dataverse" {
				if strategy == "grounding" {
					return nil, fmt.Errorf("--source %s needs --strategy copilot", s)
				}
				strategy = "copilot"
			}
			caps = append(caps, map[string]any{"name": s})
		}
		args["capabilities"] = caps
	}
	if strategy != "" {
		args["strategy"] = strategy
	}
	return args, nil
}

func (c *RetrieveCmd) Run(ctx *commands.Context) error {
	args, err := retrieveArgs(*c)
	if err != nil {
		return err
	}
	data, err := ctx.CallToolData(workIQEndpoint(), "retrieve", "retrieve", args)
	if err != nil {
		return err
	}
	// The authoritative payload is nested under a media-type key.
	if inner, ok := data["application/vnd.ms-workiq.retrieval"].(map[string]any); ok {
		data = inner
	}
	return ctx.Output.PrintItem(data)
}

// AgentsCmd lists available agents.
type AgentsCmd struct{}

func (c *AgentsCmd) Run(ctx *commands.Context) error {
	data, err := ctx.CallToolData(workIQEndpoint(), "list_agents", "list agents", map[string]any{})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- Entity tools ---

// FetchCmd reads entities by path.
type FetchCmd struct {
	Paths []string `arg:"" help:"Relative Graph paths, e.g. /me/messages"`
	Query string   `help:"Natural-language intent; enables untrusted-content sanitization of mail and events" optional:""`
}

func (c *FetchCmd) Run(ctx *commands.Context) error {
	args := map[string]any{"entityUrls": c.Paths}
	if c.Query != "" {
		args["query"] = c.Query
	}
	data, err := ctx.CallToolData(workIQEndpoint(), "fetch", "fetch", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// DownloadCmd downloads binary content.
type DownloadCmd struct {
	Path   string `arg:"" help:"Relative path to binary content, e.g. /me/drive/items/{id}/content"`
	Format string `help:"Convert on download, e.g. pdf (drive content only)" optional:""`
	Out    string `help:"Write the decoded bytes to this file instead of printing base64" optional:"" type:"path"`
}

func (c *DownloadCmd) Run(ctx *commands.Context) error {
	args := map[string]any{"path": c.Path}
	if c.Format != "" {
		args["format"] = c.Format
	}
	data, err := ctx.CallToolData(workIQEndpoint(), "fetch_blob", "fetch blob", args)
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

// CreateCmd creates an entity.
type CreateCmd struct {
	ParentPath string `arg:"" help:"Collection path, e.g. /me/events"`
	Body       string `arg:"" help:"Entity JSON"`
}

func (c *CreateCmd) Run(ctx *commands.Context) error {
	body, err := jsonBody(c.Body)
	if err != nil {
		return err
	}
	args := map[string]any{"parentUrl": c.ParentPath, "jsonBody": body}
	if ctx.DryRun {
		return ctx.ValidateDryRun(workIQEndpoint(), "create_entity", fmt.Sprintf("create an entity in %s", c.ParentPath),
			map[string]any{"action": "workiq.create", "path": c.ParentPath, "bodyLength": len(body)}, args)
	}
	data, err := ctx.CallToolData(workIQEndpoint(), "create_entity", "create entity", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintMutation("Created", data)
}

// UpdateCmd updates an entity.
type UpdateCmd struct {
	Path string `arg:"" help:"Entity path, e.g. /me/messages/{id}"`
	Body string `arg:"" help:"Fields to change, as JSON"`
	ETag string `name:"etag" help:"Only update if the entity still has this @odata.etag" optional:""`
}

func (c *UpdateCmd) Run(ctx *commands.Context) error {
	body, err := jsonBody(c.Body)
	if err != nil {
		return err
	}
	args := map[string]any{"entityUrl": c.Path, "jsonBody": body}
	if h := etagHeaders(c.ETag); h != nil {
		args["headers"] = h
	}
	if ctx.DryRun {
		return ctx.ValidateDryRun(workIQEndpoint(), "update_entity", fmt.Sprintf("update %s", c.Path),
			map[string]any{"action": "workiq.update", "path": c.Path, "bodyLength": len(body)}, args)
	}
	data, err := ctx.CallToolData(workIQEndpoint(), "update_entity", "update entity", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintMutation("Updated", data)
}

// DeleteCmd deletes an entity.
type DeleteCmd struct {
	Path string `arg:"" help:"Entity path, e.g. /me/messages/{id}"`
	ETag string `name:"etag" help:"Only delete if the entity still has this @odata.etag" optional:""`
}

func (c *DeleteCmd) Run(ctx *commands.Context) error {
	args := map[string]any{"entityUrl": c.Path}
	if h := etagHeaders(c.ETag); h != nil {
		args["headers"] = h
	}
	action := fmt.Sprintf("delete %s", c.Path)
	if ctx.DryRun {
		return ctx.ValidateDryRun(workIQEndpoint(), "delete_entity", action,
			map[string]any{"action": "workiq.delete", "path": c.Path}, args)
	}
	if err := ctx.Confirm(action); err != nil {
		return err
	}
	data, err := ctx.CallToolData(workIQEndpoint(), "delete_entity", "delete entity", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintMutation("Deleted", data)
}

// ActionCmd runs a side-effect action.
type ActionCmd struct {
	Path string `arg:"" help:"Action path, e.g. /me/messages/{id}/send"`
	Body string `arg:"" optional:"" help:"Action body JSON"`
}

func (c *ActionCmd) Run(ctx *commands.Context) error {
	// The schema requires jsonBody even for body-less actions such as /move.
	raw := c.Body
	if raw == "" {
		raw = "{}"
	}
	body, err := jsonBody(raw)
	if err != nil {
		return err
	}
	args := map[string]any{"actionUrl": c.Path, "jsonBody": body}
	if ctx.DryRun {
		return ctx.ValidateDryRun(workIQEndpoint(), "do_action", fmt.Sprintf("run action %s", c.Path),
			map[string]any{"action": "workiq.action", "path": c.Path, "bodyLength": len(c.Body)}, args)
	}
	data, err := ctx.CallToolData(workIQEndpoint(), "do_action", "run action", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintMutation("Action completed", data)
}

// CallCmd calls a read function.
type CallCmd struct {
	Path string `arg:"" help:"Function path, e.g. /me/calendarView?startDateTime=...&endDateTime=..."`
	Body string `arg:"" optional:"" help:"Function body JSON"`
}

func (c *CallCmd) Run(ctx *commands.Context) error {
	args := map[string]any{"functionUrl": c.Path}
	if c.Body != "" {
		body, err := jsonBody(c.Body)
		if err != nil {
			return err
		}
		args["jsonBody"] = body
	}
	data, err := ctx.CallToolData(workIQEndpoint(), "call_function", "call function", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// --- Schema tools ---

// PathsCmd searches available API paths.
type PathsCmd struct {
	Query string `arg:"" help:"What you want to do or a path prefix, e.g. 'reply to email' or /me/people"`
}

func (c *PathsCmd) Run(ctx *commands.Context) error {
	data, err := ctx.CallToolData(workIQEndpoint(), "search_paths", "search paths", map[string]any{"query": c.Query})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// SchemaCmd gets the schema for an operation on a path.
type SchemaCmd struct {
	Path   string `arg:"" help:"API path, e.g. /me/messages"`
	Type   string `help:"Operation type: fetch, create, update, action, or function" enum:"fetch,create,update,action,function" default:"fetch"`
	Format string `help:"Output format: cddl (server default), jsonschema, or typescript" enum:"cddl,jsonschema,typescript," default:""`
}

func (c *SchemaCmd) Run(ctx *commands.Context) error {
	args := map[string]any{"path": c.Path, "operationType": c.Type}
	if c.Format != "" {
		args["format"] = c.Format
	}
	data, err := ctx.CallToolData(workIQEndpoint(), "get_schema", "get schema", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// DiscoverCmd finds agent artifacts (skills, plugins, MCP server cards,
// agent instructions) that fit a task.
type DiscoverCmd struct {
	Intent string   `arg:"" help:"What you want to accomplish"`
	Max    int      `help:"Maximum results (1-20)" default:"10"`
	Types  []string `name:"type" help:"Artifact media type filter (repeatable), e.g. application/mcp-server-card+json" optional:""`
}

func (c *DiscoverCmd) Run(ctx *commands.Context) error {
	if c.Max < 1 || c.Max > 20 {
		return fmt.Errorf("--max must be between 1 and 20")
	}
	args := map[string]any{"intent": c.Intent}
	if c.Max != 10 {
		args["top"] = c.Max
	}
	if len(c.Types) > 0 {
		args["types"] = c.Types
	}
	data, err := ctx.CallToolData(workIQEndpoint(), "discover", "find artifacts", args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}
