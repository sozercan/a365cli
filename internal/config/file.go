package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Dir is the directory under the user's home that holds a365's files.
const Dir = ".a365"

// Path returns where a file of a365's own is kept.
func Path(name string) (string, error) {
	home, err := os.UserHomeDir()
	return filepath.Join(home, Dir, name), err
}

// ReadFile reads one of a365's own files.
func ReadFile(name string) ([]byte, error) {
	path, err := Path(name)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

// WriteFile saves v as JSON in one of a365's own files, readable only by the
// user.
func WriteFile(name string, v any) error {
	path, err := Path(name)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}

// SettingsFile holds the user's defaults.
const SettingsFile = "config.json"

// FileConfig holds optional defaults loaded from ~/.a365/config.json.
type FileConfig struct {
	ClientID string `json:"client_id,omitempty"`
	TenantID string `json:"tenant_id,omitempty"`
	Output   string `json:"output,omitempty"`   // "json", "plain", or "" (human default)
	Endpoint string `json:"endpoint,omitempty"` // override base URL
}

// LoadFileConfig reads the user's defaults. They are empty if there are none
// or they cannot be read.
func LoadFileConfig() *FileConfig {
	cfg := &FileConfig{}
	data, err := ReadFile(SettingsFile)
	if err != nil {
		return cfg
	}
	if err := json.Unmarshal(data, cfg); err != nil {
		path, _ := Path(SettingsFile)
		fmt.Fprintf(os.Stderr, "Warning: ignoring malformed config %s: %v\n", path, err)
	}
	return cfg
}
