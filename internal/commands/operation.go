package commands

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/mcp"
	"github.com/sozercan/a365cli/internal/output"
)

// object is a JSON object.
type object = map[string]any

// Operation is one tool call that a command makes. It states the call once, so
// a dry run previews and validates exactly what would be sent. Whether it only
// reads, or is a change to preview and perhaps confirm, follows from EffectOf
// rather than from each command remembering to ask.
type Operation struct {
	Service config.Service
	Tool    string
	Args    object
	// Summary completes "would ..." and "refusing to ...", and describes the
	// call in errors, e.g. "delete chat X".
	Summary string

	// Table, Limit, and Paging are for a call that returns a list: how to show
	// it, how many entries at most (0 for all), how to get more, and how to
	// find it in the response if not by name.
	Table  output.Table
	Limit  int
	Paging Paging
	Parse  func(data object) output.Page

	// Action is a change's stable name in JSON previews, e.g. "mail.send".
	Action string
	// Preview adds details to the JSON preview.
	Preview object
	// Done is printed once a change is made, e.g. "Chat deleted".
	Done string
	// ShowResult also prints what the server returned, when it holds something
	// the user needs next, such as an ID.
	ShowResult bool
}

// Paging says how a list tool splits its results into pages. The zero value is
// for a tool that gives its whole list, or one page of it.
type Paging struct {
	// SizeArg is the argument for the page size, and MaxSize its upper limit.
	SizeArg string
	MaxSize int
	// CursorArg is the argument that takes a previous page's cursor, or
	// OffsetArg the one that takes how many entries came before.
	CursorArg string
	OffsetArg string
}

// size returns how many entries to ask for, or 0 to leave it to the server. A
// cursor continues with pages of one size; an offset does not need to.
func (p Paging) size(limit, got int) int {
	if p.OffsetArg != "" {
		limit -= got
	}
	return max(0, min(limit, p.MaxSize))
}

// next returns the argument that asks for what follows a page, which was asked
// to have size entries and ends the first got. There is none after the last.
func (p Paging) next(page output.Page, size, got int) (arg string, value any) {
	switch {
	case p.CursorArg != "" && page.Next != "":
		return p.CursorArg, page.Next
	case p.OffsetArg != "" && (len(page.Rows) == size || page.Truncated && len(page.Rows) > 0):
		return p.OffsetArg, got
	default:
		return "", nil
	}
}

// Run makes a call and prints the outcome.
func (c *Context) Run(op Operation) error {
	if op.Table.Entity != "" {
		page, err := c.readList(op)
		if err != nil {
			return err
		}
		return c.Output.PrintPage(op.Table, page)
	}
	data, err := c.Do(op)
	if err != nil || data == nil {
		return err
	}
	if op.Done != "" && c.Output.Format != output.FormatJSON {
		if err := c.Output.PrintMessage(op.Done, data); err != nil || !op.ShowResult {
			return err
		}
	}
	return c.Output.PrintItem(data)
}

var errReadOnly = errors.New("batch only allows read-only operations")

// Do makes a call and returns its data. A change is only previewed under
// --dry-run, and then there is no data; one that is destructive, or not known,
// needs confirmation.
func (c *Context) Do(op Operation) (object, error) {
	effect := EffectOf(op.Service, op.Tool, op.Args)
	if c.ReadOnly && effect != EffectRead {
		return nil, errReadOnly
	}
	if c.DryRun && effect != EffectRead {
		return nil, c.preview(op)
	}
	// A missing sign-in is reported before asking about anything.
	client, err := c.client(op.Service)
	if err != nil {
		return nil, err
	}
	if effect == EffectDestructive || effect == EffectUnknown {
		if err := c.Confirm(op.Summary); err != nil {
			return nil, err
		}
	}
	if err := client.Initialize(c.Ctx); err != nil {
		return nil, fmt.Errorf("initialize: %w", err)
	}
	result, err := client.CallTool(c.Ctx, op.Tool, op.Args)
	if rpcErr, ok := errors.AsType[*mcp.RPCError](err); ok {
		return nil, fmt.Errorf("MCP error %d: %w", rpcErr.Code, rpcErr)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op.Summary, err)
	}
	return output.ExtractContent(result)
}

// preview prints what a call would do, checking its arguments against the
// schema the server publishes. A server that cannot be reached, or a schema
// that cannot be used, only skips the check.
func (c *Context) preview(op Operation) error {
	client, err := c.client(op.Service)
	if err != nil {
		return err
	}
	var result *mcp.ValidationResult
	if err := client.Initialize(c.Ctx); err == nil {
		if tools, err := client.ListToolsCached(c.Ctx); err == nil {
			result, _ = mcp.ValidateArgs(tools, op.Tool, op.Args)
		}
	}
	shown := object{"action": op.Action, "tool": op.Tool, "argKeys": sortedKeys(op.Args)}
	maps.Copy(shown, op.Preview)
	return c.Output.PrintDryRun(op.Summary, shown, result)
}

// sortedKeys returns the keys of m in order. It is never nil, so that an empty
// list stays a list in JSON.
func sortedKeys(m object) []string { return append([]string{}, slices.Sorted(maps.Keys(m))...) }

// maxExtraPages bounds paging against a server that never ends its list. Pages
// with entries bring the limit closer; these are for empty ones.
const maxExtraPages = 20

// readList reads the list a call returns, following pages up to its limit.
func (c *Context) readList(op Operation) (output.Page, error) {
	op.Args = maps.Clone(op.Args)
	list, seen := output.Page{Rows: []object{}}, map[any]bool{}
	for range max(op.Limit, 0) + maxExtraPages {
		size := op.Paging.size(op.Limit, len(list.Rows))
		if size > 0 {
			op.Args[op.Paging.SizeArg] = size
		}
		data, err := c.Do(op)
		if err != nil {
			return output.Page{}, err
		}
		page := op.page(data)
		if page.Rows == nil && len(list.Rows) == 0 {
			return page, nil // not a list; it is printed as it is
		}
		if page.Rows == nil {
			return output.Page{}, fmt.Errorf("%s: unexpected response after %d results", op.Summary, len(list.Rows))
		}
		list.Rows, list.Next, list.Truncated = append(list.Rows, page.Rows...), page.Next, page.Truncated
		arg, value := op.Paging.next(page, size, len(list.Rows))
		if arg == "" || len(list.Rows) >= op.Limit { // no limit asks for one page
			return list.Limit(op.Limit), nil
		}
		if seen[value] {
			break // pages would repeat
		}
		op.Args[arg], seen[value] = value, true
	}
	return output.Page{}, fmt.Errorf("%s: the server's paging does not end", op.Summary)
}

// page finds the list in a response.
func (op *Operation) page(data object) output.Page {
	if op.Parse != nil {
		return op.Parse(data)
	}
	return output.PageOf(data, op.Table.Entity)
}
