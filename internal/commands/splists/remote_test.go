package splists

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/testutil"
)

func TestRemoteListWriteCommandsDryRunMatchServerSchemas(t *testing.T) {
	tests := []struct {
		tool string
		cmd  interface{ Run(*commands.Context) error }
	}{
		{"deleteList", &SPLDeleteListCmd{SiteID: "site-1", ListID: "list-1", ETag: "etag-1"}},
		{"sendInviteForList", &SPLShareListCmd{ListID: "list-1", To: []string{"alice@contoso.com"}, Role: "contribute", SiteURL: "https://contoso.sharepoint.com/sites/eng", NoNotify: true}},
	}
	for _, tt := range tests {
		t.Run(tt.tool, func(t *testing.T) {
			ctx, buf := testutil.SetupTestServerWithSchemas(t, nil, testutil.SnapshotSchemas(t, "sp-remote", tt.tool))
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

func TestDeleteListRequiresConfirmation(t *testing.T) {
	ctx, _ := testutil.SetupTestServer(t, nil)
	ctx.NoInput = true
	err := (&SPLDeleteListCmd{SiteID: "site-1", ListID: "list-1"}).Run(ctx)
	if err == nil || !strings.Contains(err.Error(), "without --force") {
		t.Fatalf("expected a --force error, got %v", err)
	}
}
