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
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/mcp"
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

// Hold the first initialize until another arrives, without relying on request timings.
func TestServersProbeConcurrentAndOrdered(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var started atomic.Int32
	overlap := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req mcp.JSONRPCRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if req.Method == "initialize" {
			switch started.Add(1) {
			case 1:
				select {
				case <-overlap:
				case <-time.After(3 * time.Second):
					t.Error("no concurrent initialize")
				}
			case 2:
				close(overlap)
			}
			w.Header().Set("Mcp-Session-Id", strings.Trim(r.URL.Path, "/"))
		}
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{}}`, req.ID)
	}))
	defer server.Close()
	t.Setenv("A365_ENDPOINT", server.URL+"/")
	t.Setenv("A365_WORKIQ_ENDPOINT", server.URL+"/WorkIQ/")
	token := func(context.Context) (string, error) { return "test", nil }
	var buf bytes.Buffer
	ctx := &commands.Context{
		Ctx:                 t.Context(),
		TokenProvider:       token,
		WorkIQTokenProvider: token,
		Output:              &output.Formatter{Format: output.FormatJSON, Writer: &buf},
	}
	if err := (&APIServersCmd{Probe: true}).Run(ctx); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Servers []struct{ Service, Server, Status string }
	}
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Servers) != len(config.Servers) {
		t.Fatalf("got %d servers, want %d", len(got.Servers), len(config.Servers))
	}
	for i, row := range got.Servers {
		if row.Server != config.Servers[row.Service] || row.Status != "no tools" || (i > 0 && row.Service <= got.Servers[i-1].Service) {
			t.Errorf("unexpected probe row %d: %+v", i, row)
		}
		if id, ok := mcp.LoadSession(config.Endpoint(row.Service)); !ok || id != row.Server {
			t.Errorf("cached entry for %s = %q, want %q", row.Service, id, row.Server)
		}
	}
}

func TestListServiceToolsDeduplicatesEndpoints(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var mu sync.Mutex
	lists := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req mcp.JSONRPCRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if req.Method == "tools/list" {
			name := strings.Trim(r.URL.Path, "/")
			mu.Lock()
			lists[name]++
			mu.Unlock()
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{"tools":[{"name":%q}]}}`, req.ID, name)
			return
		}
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{}}`, req.ID)
	}))
	defer server.Close()
	t.Setenv("A365_ENDPOINT", server.URL+"/")
	ctx := &commands.Context{Ctx: t.Context(), TokenProvider: func(context.Context) (string, error) { return "test", nil }}
	services := []string{"mail", "mcp_TeamsServer", "mcp_MailTools", "teams", "mail"}
	results, err := listServiceTools(ctx, services)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != len(services) {
		t.Fatalf("got %d results, want %d", len(results), len(services))
	}
	for i, service := range services {
		result := results[i]
		if result.err != nil || len(result.tools) != 1 || result.tools[0].Name != config.ResolveServer(service) {
			t.Errorf("%s: tools = %v, err = %v", service, result.tools, result.err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(lists) != 2 || lists["mcp_MailTools"] != 1 || lists["mcp_TeamsServer"] != 1 {
		t.Errorf("tools/list calls = %v, want one per endpoint", lists)
	}
}

func TestListServiceToolsConcurrencyLimit(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("A365_ENDPOINT", "http://localhost/")
	synctest.Test(t, func(t *testing.T) {
		services := make([]string, 27)
		for i := range services {
			services[i] = fmt.Sprintf("mcp_Test%d", i)
		}
		var active, started atomic.Int32
		ctx := &commands.Context{
			Ctx: t.Context(),
			TokenProvider: func(context.Context) (string, error) {
				started.Add(1)
				if n := active.Add(1); n > 13 {
					t.Errorf("%d simultaneous probes, want at most 13", n)
				}
				// Virtual time advances only when all probes are blocked. Stop before HTTP.
				time.Sleep(time.Second)
				active.Add(-1)
				return "", context.Canceled
			},
		}
		if _, err := listServiceTools(ctx, services); err != nil {
			t.Fatal(err)
		}
		if got := int(started.Load()); got != len(services) {
			t.Errorf("started %d probes, want %d", got, len(services))
		}
	})
}
