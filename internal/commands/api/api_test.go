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
	ctx := &commands.Context{
		Ctx:           context.Background(),
		Gateway:       config.Gateway{ServersURL: server.URL},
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
	if err := (&APICallCmd{Service: "mail", Tool: "DeleteMessage", Args: "{}"}).Run(ctx); err != nil {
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

func TestAPICallConfirmsWhatCommandsConfirm(t *testing.T) {
	for _, tt := range []struct{ service, tool, args string }{
		{"mail", "DeleteMessage", "{}"},
		{"calendar", "CancelEvent", `{"eventId":"1"}`},
		{"admin", "mcp_Admin365_LicenseMgmtTools", `{"userId":"u","addLicenses":[],"removeLicenses":["sku"]}`},
		{"sharepoint", "setSensitivityLabelOnFile", `{"documentLibraryId":"d","fileId":"f","sensitivityLabelId":""}`},
		// A tool a365 has no command for may do anything.
		{"mcp_JiraServer", "getIssue", "{}"},
	} {
		tool := tt.tool
		ctx, calls := recordingServer(t, tool)
		ctx.NoInput = true
		err := (&APICallCmd{Service: tt.service, Tool: tool, Args: tt.args}).Run(ctx)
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
	for _, args := range []string{
		`{"userId":"u","addLicenses":[{"skuId":"sku"}],"removeLicenses":[]}`,
		`{"userId":"u","addLicenses":[{"skuId":"sku"}]}`,
	} {
		if err := (&APICallCmd{Service: "admin", Tool: "mcp_Admin365_LicenseMgmtTools", Args: args}).Run(ctx); err != nil {
			t.Fatalf("adding a license: %v", err)
		}
	}
	if got := calls(); len(got) != 4 || got[0] != "DeleteMessage" || got[1] != "GetMessage" {
		t.Errorf("tools/call sent = %v, want each call sent once", got)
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
	t.Setenv("A365_WORKIQ_ENDPOINT", server.URL+"/WorkIQ/")
	token := func(context.Context) (string, error) { return "test", nil }
	var buf bytes.Buffer
	ctx := &commands.Context{
		Ctx:                 t.Context(),
		Gateway:             config.Gateway{ServersURL: server.URL},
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
	if len(got.Servers) != len(config.Services) {
		t.Fatalf("got %d servers, want %d", len(got.Servers), len(config.Services))
	}
	for i, row := range got.Servers {
		service := config.MustService(row.Service)
		if row.Server != service.Server || row.Status != noTools || (i > 0 && row.Service <= got.Servers[i-1].Service) {
			t.Errorf("unexpected probe row %d: %+v", i, row)
		}
		endpoint, err := service.Endpoint(ctx.Gateway)
		if err != nil {
			t.Fatal(err)
		}
		if id, ok := mcp.LoadSession(endpoint); !ok || id != row.Server {
			t.Errorf("cached entry for %s = %q, want %q", row.Service, id, row.Server)
		}
	}
}

// However a service is named, coverage checks it once, under its own name.
func TestCoverageServicesDeduplicates(t *testing.T) {
	cmd := &APICoverageCmd{Services: []string{"mail", "mcp_TeamsServer", "mcp_MailTools", "teams", "tasks", "mcp_JiraServer"}}
	services, err := cmd.services(nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, service := range services {
		names = append(names, service.Name)
	}
	if got, want := strings.Join(names, " "), "mail teams triggers mcp_JiraServer"; got != want {
		t.Errorf("services = %s, want %s", got, want)
	}
}

func TestListServiceToolsConcurrencyLimit(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	synctest.Test(t, func(t *testing.T) {
		services := make([]config.Service, 27)
		for i := range services {
			services[i] = config.Service{Name: fmt.Sprintf("test%d", i), Server: fmt.Sprintf("mcp_Test%d", i)}
		}
		var active, started atomic.Int32
		ctx := &commands.Context{
			Ctx:     t.Context(),
			Gateway: config.Gateway{ServersURL: "http://localhost/"},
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
