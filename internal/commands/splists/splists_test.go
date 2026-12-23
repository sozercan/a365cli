package splists

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sozercan/a365cli/internal/testutil"
)

func TestSPLCreateCmd_DryRun(t *testing.T) {
	schemas := testutil.SnapshotSchemas(t, "sp-lists", "createList")
	ctx, buf := testutil.SetupTestServerWithSchemas(t, nil, schemas)
	ctx.DryRun = true

	cmd := &SPLCreateCmd{
		SiteID:      "site-001",
		DisplayName: "Project Tasks",
		Template:    "genericList",
	}
	if err := cmd.Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	assertSPLDryRunValid(t, decodeSPLDryRunResult(t, buf.String()))
}

func TestSPLAddColumnCmd_DryRun(t *testing.T) {
	schemas := testutil.SnapshotSchemas(t, "sp-lists", "createListColumn")
	ctx, buf := testutil.SetupTestServerWithSchemas(t, nil, schemas)
	ctx.DryRun = true

	cmd := &SPLAddColumnCmd{
		SiteID:         "site-001",
		ListID:         "list-001",
		Name:           "Priority",
		ColumnType:     "choice",
		ColumnSettings: `{"choices":["High","Low"]}`,
	}
	if err := cmd.Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	assertSPLDryRunValid(t, decodeSPLDryRunResult(t, buf.String()))
}

func TestSPLUpdateItemCmd_DryRunValidatesActualFields(t *testing.T) {
	schemas := testutil.SnapshotSchemas(t, "sp-lists", "updateListItem")
	ctx, buf := testutil.SetupTestServerWithSchemas(t, nil, schemas)
	ctx.DryRun = true

	cmd := &SPLUpdateItemCmd{
		SiteID: "site-001",
		ListID: "list-001",
		ItemID: "42",
		Fields: `{"Title":"Updated item"}`,
	}
	if err := cmd.Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	if strings.Contains(buf.String(), "Updated item") || strings.Contains(buf.String(), `"fields":`) {
		t.Fatalf("dry-run output leaked list item field values: %s", buf.String())
	}
	assertSPLDryRunValid(t, decodeSPLDryRunResult(t, buf.String()))
}

func decodeSPLDryRunResult(t *testing.T, output string) map[string]any {
	t.Helper()

	var result map[string]any
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, output)
	}
	if result["dry_run"] != true {
		t.Errorf("expected dry_run=true, got %v", result["dry_run"])
	}
	return result
}

func assertSPLDryRunValid(t *testing.T, result map[string]any) {
	t.Helper()

	validation, ok := result["validation"].(map[string]any)
	if !ok {
		t.Fatal("expected validation object")
	}
	if validation["valid"] != true {
		t.Errorf("expected valid=true, got %v; errors: %v", validation["valid"], validation["errors"])
	}
}

func TestSPLAddColumnCmd_ChoiceRequiresValidChoices(t *testing.T) {
	tests := []struct {
		name     string
		settings string
		wantErr  string
	}{
		{name: "missing settings", wantErr: "non-empty choices array"},
		{name: "empty choices", settings: `{"choices":[]}`, wantErr: "non-empty choices array"},
		{name: "blank choice", settings: `{"choices":[""]}`, wantErr: "non-empty strings"},
		{name: "duplicate choice", settings: `{"choices":["High","High"]}`, wantErr: "unique choices"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, _ := testutil.SetupTestServer(t, nil)
			cmd := &SPLAddColumnCmd{
				SiteID:         "site-001",
				ListID:         "list-001",
				Name:           "Priority",
				ColumnType:     "choice",
				ColumnSettings: tt.settings,
			}
			err := cmd.Run(ctx)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Run() error = %v, want substring %q", err, tt.wantErr)
			}
		})
	}
}
