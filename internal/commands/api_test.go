package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/mcp"
)

func TestServersProbeKeepsOrder(t *testing.T) {
	ctx, out := mockServer(t, func(r request) any {
		switch r.Server {
		case "mcp_MailTools":
			return object{"tools": []any{object{"name": "GetMessage"}}}
		case "mcp_TeamsServer":
			return http.StatusBadRequest
		default:
			return object{}
		}
	})
	if err := (&APIServersCmd{Probe: true}).Run(ctx); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Servers []struct {
			Service, Status string
			Tools           int
		}
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || len(got.Servers) != len(config.Services) {
		t.Fatalf("%d servers, %v; want %d", len(got.Servers), err, len(config.Services))
	}
	for i, row := range got.Servers {
		want := map[string]string{"mail": "ok", "teams": "error: list tools: HTTP 400: failed\n"}[row.Service]
		if want == "" {
			want = noTools
		}
		if row.Service != config.Services[i].Name || row.Status != want || row.Tools != 0 != (row.Service == "mail") {
			t.Errorf("row %d = %+v, want %s %q", i, row, config.Services[i].Name, want)
		}
	}
}

func TestListServiceToolsConcurrencyLimit(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	synctest.Test(t, func(t *testing.T) {
		services := make([]config.Service, 27)
		for i := range services {
			services[i] = config.Service{Name: fmt.Sprintf("test%d", i), Server: fmt.Sprintf("mcp_Test%d", i)}
		}
		var active, started, most atomic.Int32
		ctx := &Context{
			Ctx:     t.Context(),
			Gateway: config.Gateway{ServersURL: "http://localhost/"},
			Tokens: map[config.SignIn]mcp.TokenProvider{config.GatewaySignIn: func(context.Context) (string, error) {
				started.Add(1)
				n := active.Add(1)
				// Virtual time advances only when all probes are blocked. Stop before HTTP.
				time.Sleep(time.Second)
				most.Store(max(most.Load(), n))
				active.Add(-1)
				return "", context.Canceled
			}},
		}
		if _, err := listServiceTools(ctx, services); err != nil {
			t.Fatal(err)
		}
		if int(started.Load()) != len(services) || most.Load() != 13 {
			t.Errorf("started %d probes, %d at once; want %d, 13 at once", started.Load(), most.Load(), len(services))
		}
	})
}

// However a service is named, coverage checks it once, under its own name.
func TestCoverageServicesDeduplicates(t *testing.T) {
	services, err := (&APICoverageCmd{Services: []string{"mail", "mcp_TeamsServer", "mcp_MailTools", "teams", "tasks", "mcp_JiraServer"}}).services(nil)
	var names []string
	for _, service := range services {
		names = append(names, service.Name)
	}
	if got, want := strings.Join(names, " "), "mail teams triggers mcp_JiraServer"; err != nil || got != want {
		t.Errorf("services = %s, %v; want %s", got, err, want)
	}
}

// Coverage is run against a snapshot where mail has a tool that is gone and
// teams, which cannot be reached, has one that cannot be checked.
func TestCoverage(t *testing.T) {
	object1 := func(properties object, required ...any) object {
		return object{"type": "object", "properties": properties, "required": required}
	}
	for name, tt := range map[string]struct {
		services []string
		write    bool
		want     []string // changes, as "service tool change detail"
		wantMail string   // tools in the snapshot afterwards
	}{
		"compare": {
			services: []string{"teams", "mail"},
			want: []string{
				"teams  unreachable list tools: HTTP 400: failed\n",
				"mail Changed changed +param b; -param a; +required b",
				"mail New added required: x", "mail Old removed ",
			},
			wantMail: "Changed Old",
		},
		"write": {
			services: []string{"mail", "teams", "planner"}, write: true,
			want: []string{
				"mail Changed changed +param b; -param a; +required b",
				"mail New added required: x", "mail Old removed ",
				"teams  unreachable list tools: HTTP 400: failed\n", "planner  unreachable list tools: HTTP 400: failed\n",
			},
			wantMail: "Changed New",
		},
		"untracked": {
			services: []string{"mcp_CalendarTools"},
			want:     []string{"calendar  untracked not in the snapshot; add it with --write"},
			wantMail: "Changed Old",
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, out := mockServer(t, func(r request) any {
				switch r.Server {
				case "mcp_MailTools":
					return object{"tools": []any{
						object{"name": "New", "inputSchema": object1(object{}, "x")},
						object{"name": "Changed", "inputSchema": object1(object{"b": object{}}, "b")},
					}}
				case "mcp_CalendarTools":
					return object{"tools": []any{object{"name": "ListEvents"}}}
				default:
					return http.StatusBadRequest
				}
			})
			path := filepath.Join(t.TempDir(), "snapshot.json")
			if err := mcp.WriteSnapshot(path, mcp.Snapshot{
				"mail": mcp.NewSnapshotServer("mcp_MailTools", []mcp.ToolInfo{
					{Name: "Old"}, {Name: "Changed", InputSchema: object1(object{"a": object{}})},
				}),
				"teams": mcp.NewSnapshotServer("mcp_TeamsServer", []mcp.ToolInfo{{Name: "ListTeams"}}),
			}); err != nil {
				t.Fatal(err)
			}
			before, _ := os.ReadFile(path)
			err := (&APICoverageCmd{Services: tt.services, Snapshot: path, Write: tt.write}).Run(ctx)
			if (err == nil) != tt.write {
				t.Errorf("err = %v; differences are an error unless written", err)
			}
			after, _ := os.ReadFile(path)
			if !tt.write && string(before) != string(after) {
				t.Error("comparison modified the snapshot")
			}

			var got struct {
				Changes []struct{ Service, Tool, Change, Detail string }
			}
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			var changes []string
			for _, c := range got.Changes {
				changes = append(changes, fmt.Sprint(c.Service, " ", c.Tool, " ", c.Change, " ", c.Detail))
			}
			if strings.Join(changes, "|") != strings.Join(tt.want, "|") {
				t.Errorf("changes = %q\nwant %q", changes, tt.want)
			}

			snap, err := mcp.LoadSnapshot(path)
			if err != nil {
				t.Fatal(err)
			}
			var tools []string
			for _, tool := range snap["mail"].Tools {
				tools = append(tools, tool.Name)
			}
			if strings.Join(tools, " ") != tt.wantMail || len(snap["teams"].Tools) != 1 {
				t.Errorf("snapshot has mail %v and teams %v; want %s, and teams kept", tools, snap["teams"].Tools, tt.wantMail)
			}
			// Why a service cannot be read is recorded without the error text.
			if tt.write && snap["planner"].Unavailable != "returned HTTP 400" {
				t.Errorf("planner = %+v, want it recorded as unavailable", snap["planner"])
			}
		})
	}
}

// Discovery ends when the gateway stalls, even in the middle of its response.
func TestDiscoverTimesOut(t *testing.T) {
	for stall, wantErr := range map[bool]bool{false: false, true: true} {
		done := make(chan struct{})
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `[{"name":"mcp_MailTools"`)
			if stall {
				_ = http.NewResponseController(w).Flush()
				<-done
			}
			fmt.Fprint(w, "}]")
		}))
		ctx, out := mockServer(t, func(request) any { return object{} })
		ctx.Gateway = config.Gateway{ServersURL: server.URL + "/agents/"}
		if stall {
			discoverTimeout = 50 * time.Millisecond
			t.Cleanup(func() { discoverTimeout = 30 * time.Second })
		}
		result := make(chan error, 1)
		go func() { result <- (&APIDiscoverCmd{}).Run(ctx) }()
		select {
		case err := <-result:
			if (err != nil) != wantErr || !wantErr && !strings.Contains(out.String(), `"service": "mail"`) {
				t.Errorf("stalled %v: err = %v, output %s", stall, err, out)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("stalled %v: discovery hangs", stall)
		}
		close(done)
		server.Close()
	}
}

func TestParseCatalog(t *testing.T) {
	const entry = `{"mcpServerName":"mcp_MailTools","url":"https://example.com/mail"}`
	for _, body := range []string{
		`[` + entry + `]`, `{"mcpServers":[` + entry + `]}`, `{"servers":[` + entry + `]}`,
		`{"value":[{"name":"mcp_MailTools","endpoint":"https://example.com/mail"}]}`,
	} {
		servers, err := parseCatalog([]byte(body))
		if err != nil || len(servers) != 1 {
			t.Fatalf("parseCatalog(%s) = %+v, %v", body, servers, err)
		}
		if row := discoverRows(servers, false)[0]; row["name"] != "mcp_MailTools" || row["url"] != "https://example.com/mail" || row["service"] != "mail" {
			t.Errorf("%s: row = %v", body, row)
		}
	}
	for _, body := range []string{`{"error":"x"}`, `not json`, `{"mcpServers":null}`, `{"McpServers":[]}`, `{"servers":[}`, `[1]`} {
		if got, err := parseCatalog([]byte(body)); err == nil {
			t.Errorf("parseCatalog(%s) = %+v, want an error", body, got)
		}
	}
	custom := []catalogServer{{Name: "OOB_0001"}, {Name: "mcp_JiraServer"}}
	if some, all := discoverRows(custom, false), discoverRows(custom, true); len(some) != 1 || some[0]["service"] != "" || len(all) != 2 {
		t.Errorf("rows = %v, with --all %v; want custom servers hidden", some, all)
	}
}

func TestParseCatalogPreference(t *testing.T) {
	for _, body := range []string{
		" \n\t" + `{"value":[],"servers":[],"mcpServers":[{"name":"first"}],"McpServers":[]}`,
		`{"value":[],"servers":[{"name":"first"}],"mcpServers":null}`,
		`{"mcpServers":{},"servers":[1],"value":[{"name":"first"}]}`,
	} {
		got, err := parseCatalog([]byte(body))
		if err != nil || len(got) != 1 || got[0].name() != "first" {
			t.Errorf("parseCatalog(%s) = %+v, %v; want first", body, got, err)
		}
	}
	if got, err := parseCatalog([]byte(`null`)); err != nil || got != nil {
		t.Errorf("parseCatalog(null) = %+v, %v; want nil, nil", got, err)
	}
}

func TestDiscoverStableOrder(t *testing.T) {
	servers := []catalogServer{
		{Name: "Z", URL: "last"},
		{MCPServerUniqueName: "A", URL: "first"},
		{MCPServerName: "OOB_custom", Name: "B", URL: "custom"},
		{Name: "A", Endpoint: "second"},
	}
	for all, want := range map[bool]string{false: "first second last", true: "first second custom last"} {
		var urls []string
		for _, row := range discoverRows(servers, all) {
			urls = append(urls, row["url"].(string))
		}
		if got := strings.Join(urls, " "); got != want {
			t.Errorf("all=%v: got %q, want %q", all, got, want)
		}
	}
}
