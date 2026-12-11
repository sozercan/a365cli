package mcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A JSON null would otherwise load as a nil map: --write would panic on it and
// comparison would check nothing.
func TestLoadSnapshotRejectsNull(t *testing.T) {
	path := filepath.Join(t.TempDir(), "snap.json")
	if err := os.WriteFile(path, []byte("null"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSnapshot(path); err == nil || !strings.Contains(err.Error(), "expected a JSON object") {
		t.Fatalf("err = %v, want a rejection of null", err)
	}
}

func TestSnapshotRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "snap.json")
	want := Snapshot{"mail": NewSnapshotServer("mcp_MailTools", []ToolInfo{{Name: "b"}, {Name: "a", Description: "dropped"}})}
	if err := WriteSnapshot(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := LoadSnapshot(path)
	if err != nil {
		t.Fatal(err)
	}
	tools := got["mail"].Tools
	if len(tools) != 2 || tools[0].Name != "a" || tools[0].Description != "" {
		t.Errorf("tools = %+v, want sorted names without descriptions", tools)
	}
}
