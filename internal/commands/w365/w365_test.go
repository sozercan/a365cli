package w365

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/output"
	"github.com/sozercan/a365cli/internal/testutil"
)

func TestW365WriteCommandsDryRunMatchServerSchemas(t *testing.T) {
	tests := []struct {
		name string
		tool string
		cmd  interface{ Run(*commands.Context) error }
	}{
		{"start default", "mcp_W365ComputerUse_StartSession", &W365StartCmd{}},
		{"start with properties", "mcp_W365ComputerUse_StartSession", &W365StartCmd{Kind: "agentic", Width: 1920, Height: 1080, Browser: "chromium", Pool: "pool-1"}},
		{"end", "mcp_W365ComputerUse_EndSession", &W365EndCmd{SessionID: "session-1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, buf := testutil.SetupTestServerWithSchemas(t, nil, testutil.SnapshotSchemas(t, "w365", tt.tool))
			ctx.DryRun = true
			if err := tt.cmd.Run(ctx); err != nil {
				t.Fatalf("Run() error: %v\n%s", err, buf.String())
			}
			var result map[string]any
			if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
				t.Fatalf("output is not valid JSON: %v\n%s", err, buf.String())
			}
			if val, ok := result["validation"].(map[string]any); !ok || val["valid"] != true {
				t.Errorf("validation = %v, want valid against %s", result["validation"], tt.tool)
			}
		})
	}
}

func TestW365StartRejectsPoolWithoutKind(t *testing.T) {
	ctx, _ := testutil.SetupTestServer(t, nil)
	if err := (&W365StartCmd{Pool: "pool-1"}).Run(ctx); err == nil {
		t.Fatal("expected --pool without --kind to fail")
	}
}

// Table output must show the session ID needed by get and end.
func TestW365StartShowsSessionIDInTableOutput(t *testing.T) {
	ctx, buf := testutil.SetupTestServer(t, map[string]string{
		"mcp_W365ComputerUse_StartSession": `{"sessionId":"session-123","connectivityUrl":"https://example.com/connect"}`,
	})
	ctx.Output.Format = output.FormatHuman
	if err := (&W365StartCmd{}).Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	for _, want := range []string{"Session started", "session-123", "https://example.com/connect"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("output %q missing %q", buf.String(), want)
		}
	}
}
