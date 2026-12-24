package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFileConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if got := LoadFileConfig(); *got != (FileConfig{}) {
		t.Errorf("without a file: %+v, want no defaults", got)
	}
	want := FileConfig{ClientID: "client", TenantID: "tenant", Output: "json", Endpoint: "https://custom.example.com/"}
	if err := WriteFile(SettingsFile, want); err != nil {
		t.Fatal(err)
	}
	if got := LoadFileConfig(); *got != want {
		t.Errorf("read back %+v, want %+v", got, want)
	}
	path := filepath.Join(home, Dir, SettingsFile)
	if got, err := Path(SettingsFile); err != nil || got != path {
		t.Errorf("Path() = %q, %v; want %q", got, err, path)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("file = %v, %v; want it private", info, err)
	}
	if err := os.WriteFile(path, []byte("{bad json}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := LoadFileConfig(); *got != (FileConfig{}) {
		t.Errorf("malformed: %+v, want no defaults", got)
	}
}
