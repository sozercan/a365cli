package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
)

// SnapshotServer records the tools one MCP server published at snapshot time.
type SnapshotServer struct {
	Server string `json:"server"`
	// Unavailable says why the server published no tools to the account that
	// took the snapshot. Commands for it cannot be checked offline.
	Unavailable string     `json:"unavailable,omitempty"`
	Tools       []ToolInfo `json:"tools"`
}

// Snapshot maps service aliases to the tool schemas their servers published.
// It is the offline contract that command call sites are checked against.
type Snapshot map[string]SnapshotServer

// LoadSnapshot reads a snapshot file.
func LoadSnapshot(path string) (Snapshot, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s Snapshot
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("parse snapshot %s: %w", path, err)
	}
	if s == nil {
		return nil, fmt.Errorf("parse snapshot %s: expected a JSON object", path)
	}
	return s, nil
}

// NewSnapshotServer keeps only the contract-relevant parts of a tool list
// (name and input schema), sorted by tool name, so snapshots diff cleanly.
func NewSnapshotServer(server string, tools []ToolInfo) SnapshotServer {
	kept := make([]ToolInfo, len(tools))
	for i, t := range tools {
		kept[i] = ToolInfo{Name: t.Name, InputSchema: t.InputSchema}
	}
	slices.SortFunc(kept, func(a, b ToolInfo) int { return strings.Compare(a.Name, b.Name) })
	return SnapshotServer{Server: server, Tools: kept}
}

// WriteSnapshot writes s with stable formatting.
func WriteSnapshot(path string, s Snapshot) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(s); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
