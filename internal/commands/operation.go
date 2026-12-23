package commands

import (
	"errors"
	"fmt"
	"maps"

	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/mcp"
	"github.com/sozercan/a365cli/internal/output"
)

// Operation is one change a command makes. It states the tool call once, so a
// dry run previews and validates exactly the call that would be made, and
// confirmation follows from what the call does rather than from each command
// remembering to ask.
type Operation struct {
	Service config.Service
	Tool    string
	Args    map[string]any

	// Action is the operation's stable name in JSON previews, e.g. "mail.send".
	Action string
	// Summary completes "would ..." and "refusing to ...", e.g. "delete chat X".
	Summary string
	// Preview adds details to the JSON preview. It must not hold message
	// bodies or file contents; give their length instead.
	Preview map[string]any

	// Done is printed on success, e.g. "Chat deleted".
	Done string
	// ShowResult also prints what the server returned, when it holds something
	// the user needs next, such as an ID.
	ShowResult bool
}

// Execute runs a change: it previews it under --dry-run, asks for confirmation
// if it is destructive, and reports the result.
func (c *Context) Execute(op Operation) error {
	data, performed, err := c.Perform(op)
	if err != nil || !performed {
		return err
	}
	if op.ShowResult {
		return c.Output.PrintMutationResult(op.Done, data)
	}
	return c.Output.PrintMutation(op.Done, data)
}

// Perform is Execute without reporting the result. performed is false when the
// operation was only previewed.
func (c *Context) Perform(op Operation) (data map[string]any, performed bool, err error) {
	// A missing sign-in is reported before asking about anything.
	client, err := c.newClient(op.Service)
	if err != nil {
		return nil, false, err
	}
	if c.DryRun {
		return nil, false, c.preview(client, op)
	}
	switch EffectOf(op.Service, op.Tool, op.Args) {
	case EffectDestructive, EffectUnknown:
		if err := c.Confirm(op.Summary); err != nil {
			return nil, false, err
		}
	}
	data, err = c.call(client, op.Tool, op.Summary, op.Args)
	return data, err == nil, err
}

// Read calls a tool that changes nothing and returns its data. label describes
// the call in errors, e.g. "list teams".
func (c *Context) Read(service config.Service, tool, label string, args map[string]any) (map[string]any, error) {
	if EffectOf(service, tool, args) != EffectRead {
		return nil, fmt.Errorf("%s: %s tool %s is not classified as read-only; run it as an Operation", label, service.Name, tool)
	}
	client, err := c.newClient(service)
	if err != nil {
		return nil, err
	}
	return c.call(client, tool, label, args)
}

// call invokes one tool and extracts the domain data from the MCP response.
func (c *Context) call(client *mcp.Client, tool, label string, args map[string]any) (map[string]any, error) {
	if err := client.Initialize(c.Ctx); err != nil {
		return nil, fmt.Errorf("initialize: %w", err)
	}
	resp, err := client.CallTool(c.Ctx, tool, args)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", label, err)
	}

	// Servers report tool execution failures inside a successful JSON-RPC
	// result (isError or an "Error executing tool: ..." text payload). Surface
	// them as errors so the command exits non-zero instead of printing them.
	if toolErr := mcp.ToolCallError(tool, resp); toolErr != nil {
		return nil, fmt.Errorf("%s: %w", label, toolErr)
	}
	return output.ExtractContent(resp)
}

// preview prints what the operation would do, checking its arguments against
// the schema the server publishes. A server that cannot be reached only skips
// the check.
func (c *Context) preview(client *mcp.Client, op Operation) error {
	var result *mcp.ValidationResult
	if err := client.Initialize(c.Ctx); err == nil {
		if tools, err := client.ListToolsCached(c.Ctx); err == nil {
			result = validateArgs(tools, op.Tool, op.Args)
		}
	}

	shown := map[string]any{}
	maps.Copy(shown, op.Preview)
	shown["action"] = op.Action
	shown["tool"] = op.Tool
	shown["argKeys"] = SortedKeys(op.Args)
	return c.Output.PrintDryRunValidated(op.Summary, shown, result)
}

// validateArgs compiles only the requested tool's schema. An empty registry
// still reports an unknown tool, while an unparseable schema skips validation.
func validateArgs(tools []mcp.ToolInfo, toolName string, args map[string]any) *mcp.ValidationResult {
	var selected []mcp.ToolInfo
	for _, tool := range tools {
		if tool.Name == toolName {
			selected = append(selected, tool)
		}
	}
	reg, err := mcp.NewSchemaRegistry(selected)
	if err != nil {
		return nil
	}
	result := reg.Validate(toolName, args)
	return &result
}

// Paging says how a list tool splits its results into pages.
type Paging struct {
	// SizeArg is the argument for the page size, and MaxSize its upper limit.
	SizeArg string
	MaxSize int
	// CursorArg is the argument that takes a previous page's cursor.
	CursorArg string
}

// maxEmptyPages bounds paging against a server that never ends its list. Pages
// with entries need no bound: each brings the limit closer.
const maxEmptyPages = 20

// ReadList reads up to limit entries of a list (0 for one page of any size),
// following pages as needed. entity is the list's name in the response.
func (c *Context) ReadList(service config.Service, tool, label string, args map[string]any, entity string, paging Paging, limit int) (output.Page, error) {
	args = maps.Clone(args)
	if args == nil {
		args = map[string]any{}
	}
	if paging.SizeArg != "" && limit > 0 {
		args[paging.SizeArg] = limit
		if paging.MaxSize > 0 {
			args[paging.SizeArg] = min(limit, paging.MaxSize)
		}
	}

	list, emptyPages, seen := output.Page{}, 0, map[string]bool{}
	for first := true; ; first = false {
		data, err := c.Read(service, tool, label, args)
		if err != nil {
			return output.Page{}, err
		}
		page := output.PageOf(data, entity)
		switch {
		case first && page.Rows == nil:
			return page, nil // not a list; the caller prints it as it is
		case first:
			list = page
		case page.Rows == nil:
			return output.Page{}, fmt.Errorf("%s: a further page is not a list", label)
		default:
			list.Rows, list.Next = append(list.Rows, page.Rows...), page.Next
		}
		if limit <= 0 || len(list.Rows) >= limit || list.Next == "" || paging.CursorArg == "" {
			return list.Limit(limit), nil
		}
		if len(page.Rows) == 0 {
			emptyPages++
		}
		if seen[list.Next] || emptyPages > maxEmptyPages {
			return output.Page{}, errors.New(label + ": the server's paging does not end")
		}
		seen[list.Next] = true
		args[paging.CursorArg] = list.Next
	}
}
