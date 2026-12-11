package admin

import (
	"encoding/json"
	"testing"

	"github.com/sozercan/a365cli/internal/testutil"
)

func TestAdminSetLicenseCmd_DryRun(t *testing.T) {
	schemas := testutil.SnapshotSchemas(t, "admin", "mcp_Admin365_LicenseMgmtTools")
	ctx, buf := testutil.SetupTestServerWithSchemas(t, nil, schemas)
	ctx.DryRun = true

	cmd := &AdminSetLicenseCmd{
		UserID:         "00000000-0000-0000-0000-000000000000",
		AddLicenses:    []string{"sku-001"},
		RemoveLicenses: []string{"sku-002"},
	}
	if err := cmd.Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	var result map[string]any
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, buf.String())
	}
	if result["dry_run"] != true {
		t.Error("expected dry_run=true")
	}
	val, ok := result["validation"].(map[string]any)
	if !ok {
		t.Fatal("expected validation object")
	}
	if val["valid"] != true {
		t.Errorf("expected valid=true, got %v; errors: %v", val["valid"], val["errors"])
	}
}

func TestAdminSetLicenseCmd_DryRunUsesEmptyArraysForOmittedChanges(t *testing.T) {
	schemas := testutil.SnapshotSchemas(t, "admin", "mcp_Admin365_LicenseMgmtTools")
	ctx, buf := testutil.SetupTestServerWithSchemas(t, nil, schemas)
	ctx.DryRun = true

	cmd := &AdminSetLicenseCmd{
		UserID:      "00000000-0000-0000-0000-000000000000",
		AddLicenses: []string{"sku-001"},
	}
	if err := cmd.Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	var result map[string]any
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, buf.String())
	}
	if val, ok := result["validation"].(map[string]any); !ok || val["valid"] != true {
		t.Errorf("expected valid=true, got %v", result["validation"])
	}
}
