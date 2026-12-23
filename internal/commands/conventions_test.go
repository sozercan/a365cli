package commands

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCommandsReachServersThroughContext keeps two things out of command
// packages: endpoints, which a config.Service knows, and MCP clients, which
// would bypass the dry run and confirmation that Context applies. Only the API
// explorer speaks MCP itself.
func TestCommandsReachServersThroughContext(t *testing.T) {
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(source), "agent365.svc.cloud.microsoft") {
			t.Errorf("%s: names the gateway; use a config.Service", path)
		}
		if filepath.Dir(path) == "." || filepath.Dir(path) == "api" {
			return nil
		}
		for _, call := range []string{"mcp.NewClient(", ".Connect("} {
			if strings.Contains(string(source), call) {
				t.Errorf("%s: calls %s); use Context.Read or Context.Execute", path, call)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
