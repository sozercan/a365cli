package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/output"
)

// recordingServer is a mock MCP server that records the tool name of every
// tools/call it receives and publishes the given tools.
func recordingServer(t *testing.T, tools ...string) (*commands.Context, func() []string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	var mu sync.Mutex
	var calls []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			ID     int    `json:"id"`
			Method string `json:"method"`
			Params struct {
				Name string `json:"name"`
			} `json:"params"`
		}
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "tools/list":
			list := make([]map[string]any, 0, len(tools))
			for _, name := range tools {
				list = append(list, map[string]any{"name": name, "inputSchema": map[string]any{"type": "object"}})
			}
			data, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": map[string]any{"tools": list}})
			_, _ = w.Write(data)
		case "tools/call":
			mu.Lock()
			calls = append(calls, req.Params.Name)
			mu.Unlock()
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{"content":[{"type":"text","text":"{\"ok\":true}"}]}}`, req.ID)
		default:
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{}}`, req.ID)
		}
	}))
	t.Cleanup(server.Close)
	t.Setenv("A365_ENDPOINT", server.URL+"/")
	ctx := &commands.Context{
		Ctx:           context.Background(),
		TokenProvider: func(context.Context) (string, error) { return "token", nil },
		Output:        &output.Formatter{Format: output.FormatJSON, Writer: &bytes.Buffer{}},
	}
	return ctx, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), calls...)
	}
}

// Raw calls bypass the per-command guards, so api call carries its own: a dry
// run validates without calling, and destructive tools need confirmation.
func TestAPICallDryRunNeverCallsTheTool(t *testing.T) {
	ctx, calls := recordingServer(t, "DeleteMessage")
	ctx.DryRun = true
	if err := (&APICallCmd{Service: "mail", Tool: "DeleteMessage", Args: `{"id":"1"}`}).Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := calls(); len(got) != 0 {
		t.Fatalf("dry run sent tools/call %v", got)
	}
	if !strings.Contains(ctx.Output.Writer.(*bytes.Buffer).String(), `"dry_run": true`) {
		t.Errorf("expected a dry-run preview, got %s", ctx.Output.Writer.(*bytes.Buffer).String())
	}
}

// A dry run whose validation fails (here: a tool the server does not list)
// reports the failure and still never calls the tool.
func TestAPICallFailedDryRunNeverCallsTheTool(t *testing.T) {
	ctx, calls := recordingServer(t, "GetMessage")
	ctx.DryRun = true
	err := (&APICallCmd{Service: "mail", Tool: "DeleteMessage", Args: "{}"}).Run(ctx)
	if err == nil || !strings.Contains(err.Error(), "validation failed") {
		t.Fatalf("err = %v, want a validation failure", err)
	}
	if got := calls(); len(got) != 0 {
		t.Fatalf("failed dry run sent tools/call %v", got)
	}
}

func TestAPICallDestructiveToolRequiresConfirmation(t *testing.T) {
	for _, tool := range []string{"DeleteMessage", "deleteListItem", "remove_member"} {
		ctx, calls := recordingServer(t, tool)
		ctx.NoInput = true
		err := (&APICallCmd{Service: "mail", Tool: tool, Args: "{}"}).Run(ctx)
		if err == nil || !strings.Contains(err.Error(), "without --force") {
			t.Errorf("%s: err = %v, want a --force refusal", tool, err)
		}
		if got := calls(); len(got) != 0 {
			t.Errorf("%s: refused call still sent tools/call %v", tool, got)
		}
	}
}

func TestAPICallSendsWhenForcedOrNonDestructive(t *testing.T) {
	ctx, calls := recordingServer(t, "DeleteMessage", "GetMessage")
	ctx.NoInput = true
	ctx.Force = true
	if err := (&APICallCmd{Service: "mail", Tool: "DeleteMessage", Args: "{}"}).Run(ctx); err != nil {
		t.Fatalf("forced delete: %v", err)
	}
	ctx.Force = false
	if err := (&APICallCmd{Service: "mail", Tool: "GetMessage", Args: "{}"}).Run(ctx); err != nil {
		t.Fatalf("read: %v", err)
	}
	if got := calls(); len(got) != 2 || got[0] != "DeleteMessage" || got[1] != "GetMessage" {
		t.Errorf("tools/call sent = %v, want [DeleteMessage GetMessage]", got)
	}
}

func TestIsDestructiveTool(t *testing.T) {
	for name, want := range map[string]bool{
		"DeleteMessage": true, "deleteListItem": true, "remove_member": true,
		"GetMessage": false, "ListDeletedItems": false, "SendEmail": false,
	} {
		if got := isDestructiveTool(name); got != want {
			t.Errorf("isDestructiveTool(%q) = %v, want %v", name, got, want)
		}
	}
}
