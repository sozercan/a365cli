package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	sessionDir  = ".a365"
	sessionFile = "sessions.json"
	sessionTTL  = 30 * time.Minute
	toolsTTL    = 30 * time.Minute
)

// Concurrent probes share one file. Hold the lock across each entire
// read-modify-write, not across network requests or between CLI processes.
var sessionMu sync.Mutex

// endpointCache is what is cached about one endpoint. Its session and its tool
// catalog are independent: a server need not issue a session, and a new
// session does not change the tools.
type endpointCache struct {
	SessionID      string     `json:"sessionID,omitempty"`
	ExpiresAt      time.Time  `json:"expiresAt,omitzero"`
	Tools          []ToolInfo `json:"tools,omitempty"`
	ToolsExpiresAt time.Time  `json:"toolsExpiresAt,omitzero"`
}

func (e endpointCache) hasSession() bool {
	return e.SessionID != "" && time.Now().Before(e.ExpiresAt)
}

func (e endpointCache) hasTools() bool {
	return len(e.Tools) > 0 && time.Now().Before(e.ToolsExpiresAt)
}

// sessionCachePath returns ~/.a365/sessions.json.
func sessionCachePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, sessionDir, sessionFile), nil
}

// loadAllSessions reads the entire session map from disk.
func loadAllSessions() (map[string]endpointCache, error) {
	path, err := sessionCachePath()
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var sessions map[string]endpointCache
	if err := json.Unmarshal(data, &sessions); err != nil {
		return nil, err
	}
	return sessions, nil
}

// saveAllSessions writes the session map to disk.
func saveAllSessions(sessions map[string]endpointCache) error {
	path, err := sessionCachePath()
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}

	data, err := json.MarshalIndent(sessions, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0o600)
}

// LoadSession returns a cached session ID for the given endpoint if it exists
// and has not expired. Best-effort: errors are silently ignored.
func LoadSession(endpoint string) (string, bool) {
	sessionMu.Lock()
	defer sessionMu.Unlock()

	sessions, err := loadAllSessions()
	if err != nil {
		return "", false
	}

	entry := sessions[endpoint]
	if !entry.hasSession() {
		return "", false
	}
	return entry.SessionID, true
}

// SaveSession caches a session ID for the given endpoint with a 30-minute TTL.
// Best-effort: errors are silently ignored.
func SaveSession(endpoint, sessionID string) {
	updateEndpoint(endpoint, func(e *endpointCache) {
		e.SessionID, e.ExpiresAt = sessionID, time.Now().Add(sessionTTL)
	})
}

// updateEndpoint changes one endpoint's cache, starting afresh when the file is
// missing or unreadable, and drops the entry once it holds nothing current.
func updateEndpoint(endpoint string, update func(*endpointCache)) {
	sessionMu.Lock()
	defer sessionMu.Unlock()

	sessions, err := loadAllSessions()
	if err != nil || sessions == nil {
		sessions = make(map[string]endpointCache)
	}
	entry, existed := sessions[endpoint]
	update(&entry)
	switch {
	case entry.hasSession() || entry.hasTools():
		sessions[endpoint] = entry
	case existed:
		delete(sessions, endpoint)
	default:
		return
	}
	_ = saveAllSessions(sessions)
}

// ClearSessions removes every cached session and tool catalog.
// Best-effort: errors are silently ignored.
func ClearSessions() {
	sessionMu.Lock()
	defer sessionMu.Unlock()
	path, err := sessionCachePath()
	if err != nil {
		return
	}
	_ = os.Remove(path)
}

// ClearSession removes the cached session for a single endpoint, keeping its
// tool catalog. Best-effort: errors are silently ignored.
func ClearSession(endpoint string) {
	updateEndpoint(endpoint, func(e *endpointCache) {
		e.SessionID, e.ExpiresAt = "", time.Time{}
	})
}

// LoadTools returns the cached tool catalog for the given endpoint, or nil if
// there is none or it has expired. Best-effort: errors return nil.
func LoadTools(endpoint string) []ToolInfo {
	sessionMu.Lock()
	defer sessionMu.Unlock()

	sessions, err := loadAllSessions()
	if err != nil {
		return nil
	}
	if entry := sessions[endpoint]; entry.hasTools() {
		return entry.Tools
	}
	return nil
}

// SaveTools caches the tool catalog for the given endpoint with a 30-minute
// TTL. Best-effort: errors are silently ignored.
func SaveTools(endpoint string, tools []ToolInfo) {
	updateEndpoint(endpoint, func(e *endpointCache) {
		e.Tools, e.ToolsExpiresAt = tools, time.Now().Add(toolsTTL)
	})
}
