package commands

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/sozercan/a365cli/internal/auth"
	"github.com/sozercan/a365cli/internal/mcp"
	"github.com/sozercan/a365cli/internal/output"
)

func TestConfirm(t *testing.T) {
	if err := (&Context{Force: true}).Confirm("delete something"); err != nil {
		t.Errorf("with --force: %v", err)
	}
	err := (&Context{NoInput: true}).Confirm("delete something")
	if err == nil || err.Error() != "refusing to delete something without --force (non-interactive)" {
		t.Errorf("with --no-input: %v", err)
	}
}

func TestReadOnlyChecksFinalOperation(t *testing.T) {
	ctx := &Context{ReadOnly: true, Force: true, DryRun: true}
	for _, tool := range []string{"SendMessageToChat", "DeleteChat", "Unknown"} {
		_, err := ctx.Do(Operation{Service: service("teams"), Tool: tool})
		if !errors.Is(err, errReadOnly) {
			t.Errorf("%s: got %v, want read-only refusal", tool, err)
		}
	}
}

func TestDoReportsFailures(t *testing.T) {
	const failure = "Error: Error executing tool: Unknown argument: 'userId' for tool 'ListTeams'.\r\nCorrelationId: x"
	for want, result := range map[string]any{
		"list teams: HTTP 500: failed\n": http.StatusInternalServerError,
		"list teams: Error executing tool: Unknown argument: 'userId' for tool 'ListTeams'.\nCorrelationId: x": text(failure, "CorrelationId: x"),
		"list teams: Team not found.":      object{"isError": true, "content": text("Team not found.")["content"]},
		"MCP error -32601: unknown method": &mcp.RPCError{Code: -32601, Message: "unknown method"},
		"empty response":                   object{},
	} {
		ctx, _ := mockServer(t, func(request) any { return result })
		if data, err := ctx.Do(Operation{Service: service("teams"), Tool: "ListTeams", Summary: "list teams"}); err == nil || err.Error() != want {
			t.Errorf("err = %v, data = %v; want %q", err, data, want)
		}
	}
}

func sendMessage(args object) Operation {
	return Operation{
		Service: service("teams"), Tool: "SendMessageToChat", Args: args, Action: "chats.send", Summary: "send message",
		Preview: object{"contentLength": 5}, Done: "Message sent",
	}
}

// A dry run states the call that would be made, and fails if the server would
// not take it.
func TestDryRun(t *testing.T) {
	tools := object{"tools": []any{
		// An unrelated invalid schema must not cause validation to be skipped.
		object{"name": "Unrelated", "inputSchema": object{"type": "invalid"}},
		object{"name": "SendMessageToChat", "inputSchema": object{
			"type":       "object",
			"properties": object{"chatId": object{"type": "string"}, "content": object{"type": "string"}},
			"required":   []any{"chatId", "content"},
		}},
	}}
	for _, tt := range []struct {
		args    object
		tools   any
		want    string
		wantErr bool
	}{
		{object{"chatId": "c", "content": "hello"}, tools, `"valid": true`, false},
		{object{"chatId": "c"}, tools, `"valid": false`, true},
		{object{"chatId": "c"}, http.StatusBadRequest, `"validation": null`, false},
	} {
		ctx, out := mockServer(t, func(r request) any {
			if r.Method == "tools/call" {
				t.Errorf("a dry run called %s", r.Params.Name)
			}
			return tt.tools
		})
		ctx.DryRun = true
		if err := ctx.Run(sendMessage(tt.args)); (err != nil) != tt.wantErr {
			t.Errorf("%v: err = %v", tt.args, err)
		}
		for _, want := range []string{tt.want, `"dry_run": true`, `"action": "chats.send"`, `"tool": "SendMessageToChat"`, `"contentLength": 5`} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("%v: preview lacks %s:\n%s", tt.args, want, out)
			}
		}
		if strings.Contains(out.String(), "hello") {
			t.Errorf("the message's content is in the preview:\n%s", out)
		}
	}
}

func TestDryRunRequiresSignIn(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ctx := &Context{Ctx: t.Context(), DryRun: true}
	if err := ctx.Run(sendMessage(object{"chatId": "c"})); !errors.Is(err, auth.ErrNotSignedIn) {
		t.Errorf("err = %v, want ErrNotSignedIn", err)
	}
}

// A limit becomes as many pages as it takes.
func TestReadListFollowsPages(t *testing.T) {
	const total = 6000
	calls := 0
	ctx, _ := mockServer(t, func(r request) any {
		calls++
		start := 0
		if next, ok := r.Params.Args["nextLink"].(string); ok {
			fmt.Sscan(next, &start) //nolint:errcheck // a cursor this server made
		}
		messages := []any{}
		for i := start; i < min(start+int(r.Params.Args["top"].(float64)), total); i++ {
			messages = append(messages, object{"id": i})
		}
		response := object{"messages": messages}
		if end := start + len(messages); end < total {
			response["nextLink"] = strconv.Itoa(end)
		}
		return object{"structuredContent": response}
	})
	for _, tt := range []struct {
		limit, wantRows, wantCalls int
		wantMore                   bool
	}{
		{limit: 20, wantRows: 20, wantCalls: 1, wantMore: true},
		{limit: 75, wantRows: 75, wantCalls: 2, wantMore: true},
		{limit: 5500, wantRows: 5500, wantCalls: 110, wantMore: true},
		{limit: 9999, wantRows: total, wantCalls: 120},
	} {
		calls = 0
		args := object{"chatId": "c"}
		page, err := ctx.readList(Operation{Service: service("teams"), Tool: "ListChatMessages", Args: args, Table: output.Tables["chat-messages"], Limit: tt.limit, Paging: messagePaging})
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Rows) != tt.wantRows || calls != tt.wantCalls || page.More() != tt.wantMore {
			t.Errorf("limit %d: %d rows in %d calls, more %v; want %d in %d, %v", tt.limit, len(page.Rows), calls, page.More(), tt.wantRows, tt.wantCalls, tt.wantMore)
		}
		if last := page.Rows[len(page.Rows)-1]["id"]; last != float64(tt.wantRows-1) {
			t.Errorf("limit %d: last row = %v, want no row skipped or repeated", tt.limit, last)
		}
		if len(args) != 1 {
			t.Errorf("limit %d: the caller's arguments were changed to %v", tt.limit, args)
		}
	}
}

// Search hits are paged by offset, with no cursor to follow.
func TestReadListByOffset(t *testing.T) {
	var asked []string
	ctx, _ := mockServer(t, func(r request) any {
		size := int(r.Params.Args["size"].(float64))
		asked = append(asked, fmt.Sprint(r.Params.Args["from"], "+", size))
		hits := make([]any, min(size, 60-25*(len(asked)-1)))
		for i := range hits {
			hits[i] = object{"id": i}
		}
		return object{"structuredContent": object{"hits": hits}}
	})
	op := Operation{Service: service("teams"), Tool: "SearchTeamMessagesQueryParameters", Args: object{}, Limit: 100}
	if err := (&messageSearch{Max: 100}).prepare(&op); err != nil {
		t.Fatal(err)
	}
	page, err := ctx.readList(op)
	if got, want := strings.Join(asked, " "), "<nil>+25 25+25 50+25"; err != nil || len(page.Rows) != 60 || page.More() || got != want {
		t.Errorf("%d hits, more %v, err %v, asked %s; want 60 of %s", len(page.Rows), page.More(), err, got, want)
	}
}

// A server that never ends its list is noticed, whether it makes up cursors or
// goes around in circles.
func TestReadListEnds(t *testing.T) {
	for name, page := range map[string]func(call int) object{
		"new cursors": func(call int) object { return object{"messages": []any{}, "nextLink": strconv.Itoa(call)} },
		"a circle": func(call int) object {
			return object{"messages": []any{object{"id": call}}, "nextLink": strconv.Itoa(call % 2)}
		},
	} {
		calls := 0
		ctx, _ := mockServer(t, func(request) any {
			calls++
			return object{"structuredContent": page(calls)}
		})
		_, err := ctx.readList(Operation{Service: service("mail"), Tool: "SearchMessagesQueryParameters", Table: output.Tables["mail"], Args: object{}, Limit: 10, Paging: Paging{CursorArg: "nextLink"}})
		if err == nil || !strings.Contains(err.Error(), "does not end") || calls > 30 {
			t.Errorf("%s: err = %v after %d calls, want it to give up", name, err, calls)
		}
	}
}

func TestSearchHits(t *testing.T) {
	hit := object{"summary": "match", "resource": object{"id": "m1"}}
	graph := func(containers ...any) object {
		return object{"results": []any{object{"hitsContainers": containers}}}
	}
	for name, tt := range map[string]struct {
		response object
		want     int // -1 for not a list
	}{
		"flat":              {object{"hits": []any{hit}}, 1},
		"flat, no hits":     {object{"hits": []any{}}, 0},
		"Graph":             {graph(object{"hits": []any{hit}}, object{"hits": []any{hit}}), 2},
		"Graph, no hits":    {graph(object{"total": 0}), 0},
		"Graph, no results": {object{"results": []any{}}, 0},
		"something else":    {object{"message": "ok"}, -1},
		"results, no list":  {object{"results": "none"}, -1},
		"other results":     {object{"results": []any{object{"title": "x"}}}, -1},
	} {
		rows := searchHits(tt.response).Rows
		if tt.want < 0 != (rows == nil) || tt.want >= 0 && len(rows) != tt.want {
			t.Errorf("%s: %v, want %d", name, rows, tt.want)
		}
		if len(rows) > 0 && (rows[0]["id"] != "m1" || rows[0]["summary"] != "match") {
			t.Errorf("%s: message = %v, want the resource with its summary", name, rows[0])
		}
	}
}

// Commands make tool calls through Context.Do, which previews and confirms.
func TestOnlyContextCallsTools(t *testing.T) {
	allowed := map[string]string{"CallTool": "operation.go", "NewClient": "context.go discover.go"}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range files {
		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for call, where := range allowed {
			if strings.Contains(string(source), "."+call+"(") && !strings.Contains(where, path) && !strings.HasSuffix(path, "_test.go") {
				t.Errorf("%s calls %s; use Context.Do", path, call)
			}
		}
	}
}

func TestOrList(t *testing.T) {
	for want, items := range map[string][]string{"a": {"a"}, "a or b": {"a", "b"}, "a, b, or c": {"a", "b", "c"}} {
		if got := orList(items); got != want {
			t.Errorf("orList(%q) = %q, want %q", items, got, want)
		}
	}
}
