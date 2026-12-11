package testutil

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/mcp"
	"github.com/sozercan/a365cli/internal/output"
)

// SetupTestServer creates a mock MCP server and returns a wired commands.Context,
// the output buffer, and the server URL. It uses t.Setenv so cleanup is automatic.
// toolResponses maps MCP tool names to the JSON strings the mock should return
// in Content[0].Text.
func SetupTestServer(t *testing.T, toolResponses map[string]string) (*commands.Context, *bytes.Buffer) {
	return SetupTestServerWithSchemas(t, toolResponses, nil)
}

// SetupTestServerWithSchemas creates a mock MCP server that also responds to
// tools/list requests with the provided tool schemas. If toolSchemas is nil,
// tools/list returns an empty list.
func SetupTestServerWithSchemas(t *testing.T, toolResponses map[string]string, toolSchemas []mcp.ToolInfo) (*commands.Context, *bytes.Buffer) {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}

		var req struct {
			ID     int             `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("Mcp-Session-Id", "test-session-id")

		switch req.Method {
		case "initialize":
			fmt.Fprintf(w, "event: message\ndata: %s\n\n",
				MustJSON(map[string]any{
					"jsonrpc": "2.0",
					"id":      req.ID,
					"result": map[string]any{
						"protocolVersion": "2024-11-05",
						"serverInfo":      map[string]any{"name": "test", "version": "1.0"},
					},
				}))
		case "tools/call":
			var params struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			}
			json.Unmarshal(req.Params, &params) //nolint:errcheck

			respText, ok := toolResponses[params.Name]
			if !ok {
				respText = `{"message":"ok"}`
			}
			fmt.Fprintf(w, "event: message\ndata: %s\n\n",
				MustJSON(map[string]any{
					"jsonrpc": "2.0",
					"id":      req.ID,
					"result": map[string]any{
						"content": []map[string]any{
							{"type": "text", "text": respText},
						},
					},
				}))
		case "tools/list":
			tools := toolSchemas
			if tools == nil {
				tools = []mcp.ToolInfo{}
			}
			fmt.Fprintf(w, "event: message\ndata: %s\n\n",
				MustJSON(map[string]any{
					"jsonrpc": "2.0",
					"id":      req.ID,
					"result": map[string]any{
						"tools": tools,
					},
				}))
		default:
			fmt.Fprintf(w, "event: message\ndata: %s\n\n",
				MustJSON(map[string]any{
					"jsonrpc": "2.0",
					"id":      req.ID,
					"error":   map[string]any{"code": -32601, "message": "unknown method"},
				}))
		}
	}))

	t.Cleanup(func() { server.Close() })
	t.Setenv("A365_ENDPOINT", server.URL+"/")
	t.Setenv("A365_WORKIQ_ENDPOINT", server.URL+"/"+config.WorkIQServer+"/")

	var buf bytes.Buffer
	ctx := &commands.Context{
		Ctx: context.Background(),
		TokenProvider: func(ctx context.Context) (string, error) {
			return "test-token", nil
		},
		WorkIQTokenProvider: func(ctx context.Context) (string, error) {
			return "test-workiq-token", nil
		},
		Output:  &output.Formatter{Format: output.FormatJSON, Writer: &buf},
		UserUPN: "test@example.com",
	}

	return ctx, &buf
}

// MustJSON marshals v to a JSON string, panicking on error.
func MustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// SnapshotSchemas returns the named tools' schemas for service from the
// checked-in live snapshot (testdata/mcp-tools.json), so dry-run tests
// validate against what the server actually publishes. Each schema is made
// strict (additionalProperties: false at the top level) because commands must
// never send arguments a tool does not declare; many published schemas allow
// extras, which would otherwise hide misspelled argument names.
func SnapshotSchemas(t *testing.T, service string, tools ...string) []mcp.ToolInfo {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate testutil source")
	}
	snap, err := mcp.LoadSnapshot(filepath.Join(filepath.Dir(file), "..", "..", "testdata", "mcp-tools.json"))
	if err != nil {
		t.Fatalf("load snapshot: %v", err)
	}
	byName := map[string]mcp.ToolInfo{}
	for _, tool := range snap[service].Tools {
		byName[tool.Name] = tool
	}
	out := make([]mcp.ToolInfo, 0, len(tools))
	for _, name := range tools {
		tool, ok := byName[name]
		if !ok {
			t.Fatalf("snapshot has no tool %s/%s", service, name)
		}
		if schema, ok := tool.InputSchema.(map[string]any); ok {
			strict := make(map[string]any, len(schema)+1)
			for k, v := range schema {
				strict[k] = v
			}
			strict["additionalProperties"] = false
			tool.InputSchema = strict
		}
		out = append(out, tool)
	}
	return out
}
