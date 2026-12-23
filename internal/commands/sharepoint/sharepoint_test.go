package sharepoint

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/testutil"
)

func TestSPFindCmd_Run(t *testing.T) {
	ctx, buf := testutil.SetupTestServer(t, map[string]string{
		"findSite": `{"id":"site-001","displayName":"Team Site","webUrl":"https://contoso.sharepoint.com/sites/teamsite"}`,
	})

	cmd := &SPFindSiteCmd{Query: "teamsite"}
	if err := cmd.Run(ctx); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	var result map[string]any
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, buf.String())
	}
	if result["id"] != "site-001" {
		t.Errorf("expected id=site-001, got %v", result["id"])
	}
	if result["displayName"] != "Team Site" {
		t.Errorf("expected displayName=Team Site, got %v", result["displayName"])
	}
}

// Every write command's dry run must validate against the schema the server
// publishes (testdata/mcp-tools.json), not a hand-written stand-in.
func TestSPWriteCommandsDryRunMatchServerSchemas(t *testing.T) {
	transfer := SPTransferArgs{SourceLibraryID: "drive-a", ItemID: "item-1", DestLibraryID: "drive-b", DestFolderID: "folder-2", NewName: "copy.docx"}
	tests := []struct {
		tool   string
		action string
		cmd    interface{ Run(*commands.Context) error }
	}{
		{"createFolder", "sharepoint.mkdir", &SPMkdirCmd{LibraryID: "drive-a", FolderName: "Reports", ParentID: "folder-1"}},
		{"createSmallTextFile", "sharepoint.write", &SPWriteCmd{LibraryID: "drive-a", FileName: "notes.txt", Content: new("hello")}},
		{"createSmallBinaryFile", "sharepoint.write", &SPWriteCmd{LibraryID: "drive-a", FileName: "a.bin", ParentID: "folder-1", ContentBase64: new("AAE=")}},
		{"uploadFileFromUrl", "sharepoint.upload", &SPUploadCmd{SourceURL: "https://contoso.sharepoint.com/a.docx", LibraryID: "drive-a", FolderID: "folder-1", FileName: "b.docx"}},
		{"deleteFileOrFolder", "sharepoint.rm", &SPDeleteCmd{LibraryID: "drive-a", ItemID: "item-1", ETag: "etag-1"}},
		{"moveFileOrFolder", "sharepoint.mv", &SPMoveCmd{SPTransferArgs: transfer}},
		{"copyFileOrFolder", "sharepoint.cp", &SPCopyCmd{SPTransferArgs: transfer}},
		{"renameFileOrFolder", "sharepoint.rename", &SPRenameCmd{LibraryID: "drive-a", ItemID: "item-1", NewName: "final.docx"}},
		{"shareFileOrFolder", "sharepoint.share", &SPShareCmd{LibraryID: "drive-a", ItemID: "item-1", To: []string{"alice@contoso.com"}, Role: "write", Message: "fyi", NoNotify: true}},
		{"setSensitivityLabelOnFile", "sharepoint.label", &SPLabelCmd{LibraryID: "drive-a", FileID: "item-1", LabelChange: commands.LabelChange{LabelID: "label-1", Justification: "reviewed"}}},
	}
	for _, tt := range tests {
		t.Run(tt.tool, func(t *testing.T) {
			ctx, buf := testutil.SetupTestServerWithSchemas(t, nil, testutil.SnapshotSchemas(t, "sharepoint", tt.tool))
			ctx.DryRun = true

			if err := tt.cmd.Run(ctx); err != nil {
				t.Fatalf("Run() error: %v\n%s", err, buf.String())
			}
			var result map[string]any
			if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
				t.Fatalf("output is not valid JSON: %v\n%s", err, buf.String())
			}
			if result["dry_run"] != true || result["action"] != tt.action {
				t.Errorf("dry_run = %v, action = %v; want true, %s", result["dry_run"], result["action"], tt.action)
			}
			val, ok := result["validation"].(map[string]any)
			if !ok || val["valid"] != true {
				t.Errorf("validation = %v, want valid against the %s schema", result["validation"], tt.tool)
			}
			if strings.Contains(buf.String(), "AAE=") || strings.Contains(buf.String(), "hello") {
				t.Errorf("dry-run output leaked file content: %s", buf.String())
			}
		})
	}
}

func TestSPRmCmd_NoInput(t *testing.T) {
	ctx, _ := testutil.SetupTestServer(t, nil)
	ctx.NoInput = true

	cmd := &SPDeleteCmd{LibraryID: "drive-001", ItemID: "item-001"}
	err := cmd.Run(ctx)
	if err == nil {
		t.Fatal("expected error when NoInput=true and Force=false")
	}
	if !strings.Contains(err.Error(), "without --force") {
		t.Errorf("expected error about --force, got: %v", err)
	}
}

func TestSPGetCmd_RequiresIDsOrURL(t *testing.T) {
	ctx, _ := testutil.SetupTestServer(t, nil)
	for _, cmd := range []*SPGetCmd{
		{},
		{LibraryID: "drive-a"},
		{LibraryID: "drive-a", ItemID: "item-1", URL: "https://contoso.sharepoint.com/a.docx"},
	} {
		if err := cmd.Run(ctx); err == nil {
			t.Errorf("%+v: expected an argument error", *cmd)
		}
	}
}

func writeTempFile(t *testing.T, name string, content []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// --file uploads a local file through the binary tool; the preview reports
// only lengths, never the file content.
func TestSPWriteFileUsesBinaryTool(t *testing.T) {
	path := writeTempFile(t, "report.pdf", []byte("secret-file-body"))
	ctx, buf := testutil.SetupTestServerWithSchemas(t, nil, testutil.SnapshotSchemas(t, "sharepoint", "createSmallBinaryFile"))
	ctx.DryRun = true
	if err := (&SPWriteCmd{LibraryID: "drive-a", FileName: "report.pdf", File: path}).Run(ctx); err != nil {
		t.Fatalf("Run() error: %v\n%s", err, buf.String())
	}
	var result map[string]any
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}
	if val, _ := result["validation"].(map[string]any); val["valid"] != true || result["contentKind"] != "binary" {
		t.Errorf("result = %v, want a valid binary write", result)
	}
	if strings.Contains(buf.String(), "secret-file-body") || strings.Contains(buf.String(), "c2VjcmV0") {
		t.Errorf("dry-run output leaked file content: %s", buf.String())
	}
}

func TestSPWriteContentSourcesAreExclusiveAndLimited(t *testing.T) {
	file := writeTempFile(t, "a.bin", []byte("x"))
	big := writeTempFile(t, "big.bin", make([]byte, maxSPBinaryBytes+1))
	ctx, _ := testutil.SetupTestServer(t, nil)
	for name, cmd := range map[string]*SPWriteCmd{
		"content and file":   {LibraryID: "d", FileName: "a", Content: new("x"), File: file},
		"file and base64":    {LibraryID: "d", FileName: "a", File: file, ContentBase64: new("AAE=")},
		"content and base64": {LibraryID: "d", FileName: "a", Content: new("x"), ContentBase64: new("AAE=")},
		"file over 5 MB":     {LibraryID: "d", FileName: "a", File: big},
	} {
		if err := cmd.Run(ctx); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

// An empty text file and an empty local file are both valid writes, each
// through the tool its flag selects.
func TestSPWriteEmptyContent(t *testing.T) {
	empty := writeTempFile(t, "empty.bin", nil)
	for _, tt := range []struct {
		tool string
		cmd  *SPWriteCmd
	}{
		{"createSmallTextFile", &SPWriteCmd{LibraryID: "d", FileName: "empty.txt"}},
		{"createSmallBinaryFile", &SPWriteCmd{LibraryID: "d", FileName: "empty.bin", File: empty}},
	} {
		ctx, buf := testutil.SetupTestServerWithSchemas(t, nil, testutil.SnapshotSchemas(t, "sharepoint", tt.tool))
		ctx.DryRun = true
		if err := tt.cmd.Run(ctx); err != nil {
			t.Fatalf("%s: %v\n%s", tt.tool, err, buf.String())
		}
		if !strings.Contains(buf.String(), `"valid": true`) {
			t.Errorf("%s: expected a valid dry run, got %s", tt.tool, buf.String())
		}
	}
}
