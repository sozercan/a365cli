package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/mcp"
	"github.com/sozercan/a365cli/internal/output"
)

func TestConfirm_Force(t *testing.T) {
	ctx := &Context{
		Ctx:   context.Background(),
		Force: true,
	}
	if err := ctx.Confirm("delete something"); err != nil {
		t.Fatalf("Confirm() with Force=true should return nil, got: %v", err)
	}
}

func TestConfirm_NoInput(t *testing.T) {
	ctx := &Context{
		Ctx:     context.Background(),
		NoInput: true,
	}
	err := ctx.Confirm("delete something")
	if err == nil {
		t.Fatal("Confirm() with NoInput=true should return error")
	}
	if got := err.Error(); got != "refusing to delete something without --force (non-interactive)" {
		t.Errorf("unexpected error message: %q", got)
	}
}

func TestRead_Success(t *testing.T) {
	var gotTool string
	var gotArgs map[string]any
	server := setupMockMCPCallServer(t, func(w http.ResponseWriter, reqID int, params toolCallParams) {
		gotTool = params.Name
		gotArgs = params.Arguments
		writeMCPSSE(t, w, reqID, map[string]any{
			"result": map[string]any{
				"content": []map[string]any{
					{"type": "text", "text": `{"results":[{"title":"Contoso"}]}`},
				},
			},
		})
	})

	ctx := &Context{
		Ctx:           context.Background(),
		Gateway:       config.Gateway{ServersURL: server.URL},
		TokenProvider: func(ctx context.Context) (string, error) { return "test-token", nil },
		Output:        &output.Formatter{Format: output.FormatJSON},
	}

	data, err := ctx.Read(config.MustService("websearch"), "SearchWeb", "search web", map[string]any{"query": "contoso"})
	if err != nil {
		t.Fatalf("Read() error: %v", err)
	}
	if gotTool != "SearchWeb" {
		t.Fatalf("tool = %q, want SearchWeb", gotTool)
	}
	if gotArgs["query"] != "contoso" {
		t.Fatalf("query arg = %v, want contoso", gotArgs["query"])
	}
	results, ok := data["results"].([]any)
	if !ok || len(results) != 1 {
		t.Fatalf("results = %#v, want one result", data["results"])
	}
}

func TestRead_ToolCallErrorIncludesAction(t *testing.T) {
	server := setupMockMCPCallServer(t, func(w http.ResponseWriter, _ int, _ toolCallParams) {
		http.Error(w, "upstream failed", http.StatusInternalServerError)
	})

	ctx := &Context{
		Ctx:           context.Background(),
		Gateway:       config.Gateway{ServersURL: server.URL},
		TokenProvider: func(ctx context.Context) (string, error) { return "test-token", nil },
		Output:        &output.Formatter{Format: output.FormatJSON},
	}

	_, err := ctx.Read(config.MustService("websearch"), "SearchWeb", "search web", map[string]any{"query": "contoso"})
	if err == nil {
		t.Fatal("Read() expected error")
	}
	if got := err.Error(); !strings.Contains(got, "search web: HTTP 500") {
		t.Fatalf("error = %q, want action and HTTP status", got)
	}
}

func TestRead_ToolFailureReturnsError(t *testing.T) {
	tests := []struct {
		name    string
		result  map[string]any
		wantErr string
	}{
		{
			name: "error executing tool text",
			result: map[string]any{
				"content": []map[string]any{
					{"type": "text", "text": "Error: Error executing tool: Unknown argument: 'userId' for tool 'ListTeams'.\r\nCorrelationId: 00000000-0000-0000-0000-000000000000"},
					{"type": "text", "text": "CorrelationId: 00000000-0000-0000-0000-000000000000"},
				},
			},
			wantErr: "list teams: Error executing tool: Unknown argument: 'userId' for tool 'ListTeams'.\nCorrelationId: 00000000-0000-0000-0000-000000000000",
		},
		{
			name: "isError flag",
			result: map[string]any{
				"isError": true,
				"content": []map[string]any{
					{"type": "text", "text": "Team not found."},
				},
			},
			wantErr: "list teams: Team not found.",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := setupMockMCPCallServer(t, func(w http.ResponseWriter, reqID int, _ toolCallParams) {
				writeMCPSSE(t, w, reqID, map[string]any{"result": tt.result})
			})

			ctx := &Context{
				Ctx:           context.Background(),
				Gateway:       config.Gateway{ServersURL: server.URL},
				TokenProvider: func(ctx context.Context) (string, error) { return "test-token", nil },
				Output:        &output.Formatter{Format: output.FormatJSON},
			}

			data, err := ctx.Read(config.MustService("teams"), "ListTeams", "list teams", nil)
			if err == nil {
				t.Fatalf("Read() expected error, got data %v", data)
			}
			if got := err.Error(); got != tt.wantErr {
				t.Fatalf("error = %q, want %q", got, tt.wantErr)
			}
			var toolErr *mcp.ToolError
			if !errors.As(err, &toolErr) {
				t.Fatalf("expected *mcp.ToolError in chain, got %T", err)
			}
		})
	}
}

type toolCallParams struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

func setupMockMCPCallServer(t *testing.T, onToolCall func(http.ResponseWriter, int, toolCallParams)) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			ID     int             `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		json.Unmarshal(body, &req) //nolint:errcheck

		switch req.Method {
		case "initialize":
			writeMCPSSE(t, w, req.ID, map[string]any{
				"result": map[string]any{
					"protocolVersion": "2024-11-05",
					"serverInfo":      map[string]any{"name": "test", "version": "1.0"},
				},
			})
		case "tools/call":
			var params toolCallParams
			json.Unmarshal(req.Params, &params) //nolint:errcheck
			onToolCall(w, req.ID, params)
		default:
			writeMCPSSE(t, w, req.ID, map[string]any{
				"error": map[string]any{"code": -32601, "message": "unknown method"},
			})
		}
	}))
	t.Cleanup(func() { server.Close() })
	return server
}

func writeMCPSSE(t *testing.T, w http.ResponseWriter, reqID int, payload map[string]any) {
	t.Helper()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Mcp-Session-Id", "test-session")
	payload["jsonrpc"] = "2.0"
	payload["id"] = reqID
	fmt.Fprintf(w, "event: message\ndata: %s\n\n", mustJSON(payload))
}

// setupMockMCPServer creates an httptest server that handles initialize and tools/list
// for dry-run tests.
func setupMockMCPServer(t *testing.T, toolSchemas []mcp.ToolInfo) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			ID     int    `json:"id"`
			Method string `json:"method"`
		}
		json.Unmarshal(body, &req) //nolint:errcheck

		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Mcp-Session-Id", "test-session")

		switch req.Method {
		case "initialize":
			fmt.Fprintf(w, "event: message\ndata: %s\n\n",
				mustJSON(map[string]any{
					"jsonrpc": "2.0", "id": req.ID,
					"result": map[string]any{
						"protocolVersion": "2024-11-05",
						"serverInfo":      map[string]any{"name": "test", "version": "1.0"},
					},
				}))
		case "tools/list":
			tools := toolSchemas
			if tools == nil {
				tools = []mcp.ToolInfo{}
			}
			fmt.Fprintf(w, "event: message\ndata: %s\n\n",
				mustJSON(map[string]any{
					"jsonrpc": "2.0", "id": req.ID,
					"result": map[string]any{"tools": tools},
				}))
		default:
			fmt.Fprintf(w, "event: message\ndata: %s\n\n",
				mustJSON(map[string]any{
					"jsonrpc": "2.0", "id": req.ID,
					"error": map[string]any{"code": -32601, "message": "unknown method"},
				}))
		}
	}))
	t.Cleanup(func() { server.Close() })
	return server
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func sendMessage(args map[string]any) Operation {
	return Operation{
		Service: config.MustService("teams"),
		Tool:    "SendMessageToChat",
		Args:    args,
		Action:  "chats.send",
		Summary: "send message",
		Preview: map[string]any{"chatId": args["chatId"], "contentLength": 5},
		Done:    "Message sent",
	}
}

func TestExecuteDryRun_ValidArgs(t *testing.T) {
	schemas := []mcp.ToolInfo{
		{
			Name: "SendMessageToChat",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"chatId":  map[string]any{"type": "string"},
					"content": map[string]any{"type": "string"},
				},
				"required": []any{"chatId", "content"},
			},
		},
	}
	server := setupMockMCPServer(t, schemas)

	var buf bytes.Buffer
	ctx := &Context{
		Ctx:           context.Background(),
		Gateway:       config.Gateway{ServersURL: server.URL},
		TokenProvider: func(ctx context.Context) (string, error) { return "test-token", nil },
		Output:        &output.Formatter{Format: output.FormatJSON, Writer: &buf},
		DryRun:        true,
	}

	args := map[string]any{"chatId": "abc", "content": "hello"}
	err := ctx.Execute(sendMessage(args))
	if err != nil {
		t.Fatalf("a dry run with valid args should not error: %v", err)
	}

	var parsed map[string]any
	if err := json.Unmarshal(buf.Bytes(), &parsed); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}
	if parsed["dry_run"] != true {
		t.Error("expected dry_run=true")
	}
	if parsed["action"] != "chats.send" || parsed["tool"] != "SendMessageToChat" || fmt.Sprint(parsed["argKeys"]) != "[chatId content]" {
		t.Errorf("preview = %v, want the call that would be made", parsed)
	}
	if strings.Contains(buf.String(), "hello") {
		t.Error("message content leaked into the preview")
	}
	val, ok := parsed["validation"].(map[string]any)
	if !ok {
		t.Fatal("expected validation object")
	}
	if val["valid"] != true {
		t.Error("expected valid=true")
	}
}

func TestExecuteDryRun_InvalidArgs(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	schemas := []mcp.ToolInfo{
		// An unrelated invalid schema must not cause validation to be skipped.
		{Name: "Unrelated", InputSchema: map[string]any{"type": "invalid"}},
		{
			Name: "SendMessageToChat",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"chatId":  map[string]any{"type": "string"},
					"content": map[string]any{"type": "string"},
				},
				"required": []any{"chatId", "content"},
			},
		},
	}
	server := setupMockMCPServer(t, schemas)

	var buf bytes.Buffer
	ctx := &Context{
		Ctx:           context.Background(),
		Gateway:       config.Gateway{ServersURL: server.URL},
		TokenProvider: func(ctx context.Context) (string, error) { return "test-token", nil },
		Output:        &output.Formatter{Format: output.FormatJSON, Writer: &buf},
		DryRun:        true,
	}

	args := map[string]any{"chatId": "abc"} // missing required "content"
	err := ctx.Execute(sendMessage(args))
	if err == nil {
		t.Fatal("a dry run with invalid args should return error")
	}

	var parsed map[string]any
	if err := json.Unmarshal(buf.Bytes(), &parsed); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}
	val, ok := parsed["validation"].(map[string]any)
	if !ok {
		t.Fatal("expected validation object")
	}
	if val["valid"] != false {
		t.Error("expected valid=false")
	}
}

func TestExecuteDryRun_ServerUnreachable(t *testing.T) {
	var buf bytes.Buffer
	ctx := &Context{
		Ctx:           context.Background(),
		Gateway:       config.Gateway{ServersURL: "http://127.0.0.1:1"},
		TokenProvider: func(ctx context.Context) (string, error) { return "test-token", nil },
		Output:        &output.Formatter{Format: output.FormatHuman, Writer: &buf},
		DryRun:        true,
	}

	args := map[string]any{"chatId": "abc"}
	err := ctx.Execute(sendMessage(args))
	if err != nil {
		t.Fatalf("a dry run should degrade gracefully, got error: %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, "Dry run: would send message") {
		t.Error("expected dry run message")
	}
	if !strings.Contains(out, "Validation skipped") {
		t.Error("expected validation skipped warning")
	}
}

func TestExecuteDryRun_RequiresSignIn(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ctx := &Context{Ctx: context.Background(), Output: &output.Formatter{Writer: io.Discard}, DryRun: true}
	if err := ctx.Execute(sendMessage(map[string]any{"chatId": "abc"})); !errors.Is(err, errSignInRequired) {
		t.Fatalf("err = %v, want errSignInRequired", err)
	}
}

// Read is only for tools that change nothing, so a change cannot skip the dry
// run and confirmation by mistake.
func TestReadRefusesChanges(t *testing.T) {
	server := setupMockMCPCallServer(t, func(_ http.ResponseWriter, _ int, params toolCallParams) {
		t.Errorf("tool %s was called", params.Name)
	})
	ctx := &Context{
		Ctx:           context.Background(),
		Gateway:       config.Gateway{ServersURL: server.URL},
		TokenProvider: func(context.Context) (string, error) { return "test-token", nil },
	}
	for _, tool := range []string{"SendMessageToChat", "DeleteChat", "NoSuchTool"} {
		if _, err := ctx.Read(config.MustService("teams"), tool, "read", nil); err == nil {
			t.Errorf("Read(%s) succeeded", tool)
		}
	}
}

// ReadList turns a limit into as many pages as it takes.
func TestReadListFollowsPages(t *testing.T) {
	const total = 6000
	var sizes []any
	server := setupMockMCPCallServer(t, func(w http.ResponseWriter, reqID int, params toolCallParams) {
		sizes = append(sizes, params.Arguments["top"])
		start := 0
		if next, ok := params.Arguments["nextLink"].(string); ok {
			fmt.Sscan(next, &start) //nolint:errcheck
		}
		messages := []map[string]any{}
		for i := start; i < min(start+int(params.Arguments["top"].(float64)), total); i++ {
			messages = append(messages, map[string]any{"id": i})
		}
		response := map[string]any{"messages": messages}
		if end := start + len(messages); end < total {
			response["nextLink"] = fmt.Sprint(end)
		}
		writeMCPSSE(t, w, reqID, map[string]any{"result": map[string]any{"structuredContent": response}})
	})
	ctx := &Context{
		Ctx:           context.Background(),
		Gateway:       config.Gateway{ServersURL: server.URL},
		TokenProvider: func(context.Context) (string, error) { return "test-token", nil },
	}
	paging := Paging{SizeArg: "top", MaxSize: 50, CursorArg: "nextLink"}

	for _, tt := range []struct {
		limit, wantRows, wantCalls int
		wantMore                   bool
	}{
		{limit: 20, wantRows: 20, wantCalls: 1, wantMore: true},
		{limit: 75, wantRows: 75, wantCalls: 2, wantMore: true},
		{limit: 5500, wantRows: 5500, wantCalls: 110, wantMore: true},
		{limit: 9999, wantRows: total, wantCalls: 120},
	} {
		sizes = nil
		args := map[string]any{"chatId": "c"}
		page, err := ctx.ReadList(config.MustService("teams"), "ListChatMessages", "list chat messages", args, "messages", paging, tt.limit)
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Rows) != tt.wantRows || len(sizes) != tt.wantCalls || page.More() != tt.wantMore {
			t.Errorf("limit %d: %d rows in %d calls, more %v; want %d in %d, %v", tt.limit, len(page.Rows), len(sizes), page.More(), tt.wantRows, tt.wantCalls, tt.wantMore)
		}
		if last := page.Rows[len(page.Rows)-1]["id"]; last != float64(tt.wantRows-1) {
			t.Errorf("limit %d: last row = %v, want no row skipped or repeated", tt.limit, last)
		}
		if len(args) != 1 {
			t.Errorf("limit %d: the caller's arguments were changed to %v", tt.limit, args)
		}
	}
}

// The pages of a list share a connection and one handshake.
func TestReadListReusesConnection(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var connections, handshakes, calls atomic.Int32
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req mcp.JSONRPCRequest
		json.NewDecoder(r.Body).Decode(&req) //nolint:errcheck
		w.Header().Set("Content-Type", "application/json")
		if req.Method == "initialize" {
			handshakes.Add(1)
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{}}`+"\n", req.ID)
			return
		}
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{"structuredContent":{"messages":[{"id":"m"}],"nextLink":"%d"}}}`+"\n", req.ID, calls.Add(1))
	}))
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			connections.Add(1)
		}
	}
	server.Start()
	defer server.Close()

	ctx := &Context{
		Ctx:           context.Background(),
		Gateway:       config.Gateway{ServersURL: server.URL},
		TokenProvider: func(context.Context) (string, error) { return "test-token", nil },
	}
	page, err := ctx.ReadList(config.MustService("mail"), "SearchMessagesQueryParameters", "search", nil, "messages", Paging{CursorArg: "nextLink"}, 10)
	if err != nil || len(page.Rows) != 10 {
		t.Fatalf("rows = %d, err = %v", len(page.Rows), err)
	}
	if connections.Load() != 1 || handshakes.Load() != 1 {
		t.Errorf("%d connections and %d handshakes for 10 pages, want one of each", connections.Load(), handshakes.Load())
	}
}

func BenchmarkValidateArgs(b *testing.B) {
	snap, err := mcp.LoadSnapshot("../../testdata/mcp-tools.json")
	if err != nil {
		b.Fatal(err)
	}
	tools := snap["teams"].Tools
	args := map[string]any{"chatId": "abc"}
	b.ReportAllocs()
	for b.Loop() {
		if result := validateArgs(tools, "DeleteChat", args); result == nil || !result.Valid {
			b.Fatalf("unexpected validation result: %+v", result)
		}
	}
}
