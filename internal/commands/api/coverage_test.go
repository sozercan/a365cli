package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/mcp"
	"github.com/sozercan/a365cli/internal/output"
)

// setupCoverage serves mail (reachable, publishing GetMessage) and teams
// (HTTP 500), and writes a snapshot where mail has a stale tool and teams has
// ListTeams.
func setupCoverage(t *testing.T) (*commands.Context, string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/mcp_MailTools/") {
			http.Error(w, "unavailable", http.StatusInternalServerError)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req mcp.JSONRPCRequest
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		if req.Method == "tools/list" {
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{"tools":[{"name":"GetMessage","inputSchema":{"type":"object"}}]}}`, req.ID)
			return
		}
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{}}`, req.ID)
	}))
	t.Cleanup(server.Close)

	path := filepath.Join(t.TempDir(), "mcp-tools.json")
	if err := mcp.WriteSnapshot(path, mcp.Snapshot{
		"mail":  mcp.NewSnapshotServer("mcp_MailTools", []mcp.ToolInfo{{Name: "OldTool"}}),
		"teams": mcp.NewSnapshotServer("mcp_TeamsServer", []mcp.ToolInfo{{Name: "ListTeams"}}),
	}); err != nil {
		t.Fatal(err)
	}
	ctx := &commands.Context{
		Ctx:           context.Background(),
		Gateway:       config.Gateway{ServersURL: server.URL},
		TokenProvider: func(context.Context) (string, error) { return "token", nil },
		Output:        &output.Formatter{Format: output.FormatJSON, Writer: &bytes.Buffer{}},
	}
	return ctx, path
}

// --write refreshes reachable services and keeps unreachable ones as they were.
func TestCoverageWriteUpdatesReachableAndKeepsUnreachable(t *testing.T) {
	ctx, path := setupCoverage(t)
	cmd := &APICoverageCmd{Services: []string{"mail", "teams"}, Snapshot: path, Write: true}
	if err := cmd.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	snap, err := mcp.LoadSnapshot(path)
	if err != nil {
		t.Fatal(err)
	}
	if tools := snap["mail"].Tools; len(tools) != 1 || tools[0].Name != "GetMessage" {
		t.Errorf("mail tools = %+v, want the live GetMessage", tools)
	}
	if tools := snap["teams"].Tools; len(tools) != 1 || tools[0].Name != "ListTeams" {
		t.Errorf("teams tools = %+v, want the previous entry kept", tools)
	}
}

// Comparison exits non-zero on drift and leaves the snapshot untouched.
func TestCoverageCompareReportsDriftWithoutWriting(t *testing.T) {
	ctx, path := setupCoverage(t)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	err = (&APICoverageCmd{Services: []string{"teams", "mail"}, Snapshot: path}).Run(ctx)
	if err == nil || !strings.Contains(err.Error(), "difference") {
		t.Fatalf("err = %v, want a drift error", err)
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Error("comparison modified the snapshot")
	}
	out := ctx.Output.Writer.(*bytes.Buffer).String()
	if strings.Index(out, `"unreachable"`) > strings.Index(out, `"added"`) {
		t.Errorf("expected teams changes before mail: %s", out)
	}
	for _, want := range []string{`"added"`, `"removed"`, `"unreachable"`} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %s change: %s", want, out)
		}
	}
}

// A service that cannot be read is recorded with the reason, without the error
// text, unless the snapshot already has its tools.
func TestCoverageWriteRecordsWhyAServiceIsUnavailable(t *testing.T) {
	ctx, path := setupCoverage(t)
	if err := (&APICoverageCmd{Services: []string{"planner"}, Snapshot: path, Write: true}).Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	snap, err := mcp.LoadSnapshot(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := snap["planner"]; got.Server != "mcp_PlannerServer" || got.Unavailable != "returned HTTP 500" || len(got.Tools) != 0 {
		t.Errorf("planner = %+v, want it recorded as unavailable", got)
	}
}

// A service missing from the snapshot has not drifted.
func TestCoverageReportsUntrackedServiceOnce(t *testing.T) {
	ctx, path := setupCoverage(t)
	snap, err := mcp.LoadSnapshot(path)
	if err != nil {
		t.Fatal(err)
	}
	delete(snap, "mail")
	if err := mcp.WriteSnapshot(path, snap); err != nil {
		t.Fatal(err)
	}
	if err := (&APICoverageCmd{Services: []string{"mcp_MailTools"}, Snapshot: path}).Run(ctx); err == nil {
		t.Error("expected a non-zero exit")
	}
	out := ctx.Output.Writer.(*bytes.Buffer).String()
	if !strings.Contains(out, `"untracked"`) || strings.Contains(out, `"added"`) {
		t.Errorf("output = %s, want one untracked row", out)
	}
}
