package knowledge

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/sozercan/a365cli/internal/testutil"
)

func TestKnowledgeConfigureCmd_DryRunValidatesActualArgs(t *testing.T) {
	schemas := testutil.SnapshotSchemas(t, "knowledge", "configure_federated_knowledge")
	ctx, buf := testutil.SetupTestServerWithSchemas(t, nil, schemas)
	ctx.DryRun = true

	cmd := &KnowledgeConfigureCmd{
		ConsumerID:  "consumer-001",
		SourceType:  "sharepoint",
		DisplayName: "Internal Engineering Docs",
		Description: "Confidential engineering documentation source",
		Config:      `{"siteUrl":"https://contoso.sharepoint.com/sites/confidential"}`,
	}
	if err := cmd.Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	result := decodeDryRunResult(t, buf.Bytes())
	assertDryRunValid(t, result)
	if fmt.Sprint(result["configKeys"]) != "[siteUrl]" || strings.Contains(buf.String(), "sites/confidential") {
		t.Errorf("preview = %v, want the names of the settings without their values", result)
	}
	if result["display_name_len"] != float64(len(cmd.DisplayName)) {
		t.Errorf("expected display_name_len=%d, got %v", len(cmd.DisplayName), result["display_name_len"])
	}
	if result["description_len"] != float64(len(cmd.Description)) {
		t.Errorf("expected description_len=%d, got %v", len(cmd.Description), result["description_len"])
	}
	if strings.Contains(buf.String(), cmd.DisplayName) || strings.Contains(buf.String(), cmd.Description) {
		t.Fatalf("dry-run output leaked knowledge source text: %s", buf.String())
	}
}

func TestKnowledgeIngestCmd_DryRunValidatesActualArgs(t *testing.T) {
	schemas := testutil.SnapshotSchemas(t, "knowledge", "ingest_federated_knowledge")
	ctx, buf := testutil.SetupTestServerWithSchemas(t, nil, schemas)
	ctx.DryRun = true

	cmd := &KnowledgeIngestCmd{
		ConsumerID: "consumer-001",
		ConfigID:   "config-001",
	}
	if err := cmd.Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	assertDryRunValid(t, decodeDryRunResult(t, buf.Bytes()))
}

func TestKnowledgeDeleteCmd_DryRunValidatesActualArgs(t *testing.T) {
	schemas := testutil.SnapshotSchemas(t, "knowledge", "delete_federated_knowledge")
	ctx, buf := testutil.SetupTestServerWithSchemas(t, nil, schemas)
	ctx.DryRun = true

	cmd := &KnowledgeDeleteCmd{
		ConsumerID: "consumer-001",
		ConfigID:   "config-001",
	}
	if err := cmd.Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	assertDryRunValid(t, decodeDryRunResult(t, buf.Bytes()))
}

func decodeDryRunResult(t *testing.T, data []byte) map[string]any {
	t.Helper()

	var result map[string]any
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, data)
	}
	return result
}

func assertDryRunValid(t *testing.T, result map[string]any) {
	t.Helper()

	if result["dry_run"] != true {
		t.Errorf("expected dry_run=true, got %v", result["dry_run"])
	}
	validation, ok := result["validation"].(map[string]any)
	if !ok {
		t.Fatal("expected validation object")
	}
	if validation["valid"] != true {
		t.Fatalf("expected valid=true, got %v; errors: %v", validation["valid"], validation["errors"])
	}
}
