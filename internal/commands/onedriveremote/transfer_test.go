package onedriveremote

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/output"
	"github.com/sozercan/a365cli/internal/testutil"
)

func TestNewOneDriveWriteCommandsDryRunMatchServerSchemas(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.bin")
	if err := os.WriteFile(path, []byte("secret-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		tool string
		cmd  interface{ Run(*commands.Context) error }
	}{
		{"createSmallBinaryFileInMyOnedrive", &ODRUploadCmd{Path: path, ParentID: "folder-1"}},
		{"copyFileOrFolderInMyOnedrive", &ODRCpCmd{ItemID: "item-1", DestFolderID: "folder-2", NewName: "copy.pdf"}},
		{"moveFileOrFolderInMyOnedrive", &ODRMvCmd{ItemID: "item-1", DestFolderID: "folder-2", NewName: "copy.pdf"}},
		{"moveSmallFileInMyOnedrive", &ODRMvCmd{ItemID: "item-1", DestFolderID: "folder-2", ETag: "etag-1"}},
	}
	for _, tt := range tests {
		t.Run(tt.tool, func(t *testing.T) {
			ctx, buf := testutil.SetupTestServerWithSchemas(t, nil, testutil.SnapshotSchemas(t, "onedrive-remote", tt.tool))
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
			if strings.Contains(buf.String(), "c2VjcmV0") {
				t.Errorf("dry-run output leaked file content: %s", buf.String())
			}
		})
	}
}

func TestODRUploadRejectsOversizedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "big.bin")
	if err := os.WriteFile(path, make([]byte, maxBinaryUploadBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, _ := testutil.SetupTestServer(t, nil)
	err := (&ODRUploadCmd{Path: path}).Run(ctx)
	if err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("expected a size-limit error, got %v", err)
	}
}

func TestODRCatBinarySelectsBinaryTool(t *testing.T) {
	ctx, buf := testutil.SetupTestServer(t, map[string]string{
		"readSmallBinaryFileFromMyOnedrive": `{"base64Content":"AAE="}`,
	})
	if err := (&ODRCatCmd{FileID: "file-1", Binary: true}).Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	if !strings.Contains(buf.String(), "AAE=") {
		t.Errorf("unexpected output: %s", buf.String())
	}
}

// Table output must show the operation token needed by status.
func TestODRCpShowsOperationTokenInTableOutput(t *testing.T) {
	ctx, buf := testutil.SetupTestServer(t, map[string]string{
		"copyFileOrFolderInMyOnedrive": `{"operationToken":"op-123"}`,
	})
	ctx.Output.Format = output.FormatHuman
	if err := (&ODRCpCmd{ItemID: "item-1", DestFolderID: "folder-1"}).Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	if !strings.Contains(buf.String(), "op-123") {
		t.Errorf("output %q missing the operation token", buf.String())
	}
}

func TestODRGetTakesOneReference(t *testing.T) {
	ctx, _ := testutil.SetupTestServer(t, nil)
	for _, cmd := range []*ODRGetCmd{{}, {FileOrFolderID: "item-1", URL: "https://contoso.sharepoint.com/a.docx"}} {
		if err := cmd.Run(ctx); err == nil {
			t.Errorf("%+v: expected an argument error", *cmd)
		}
	}
}
