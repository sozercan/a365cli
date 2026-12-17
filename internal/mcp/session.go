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
)

// Concurrent probes share one file. Hold the lock across each entire
// read-modify-write, not across network requests or between CLI processes.
var sessionMu sync.Mutex

// sessionEntry is a single cached MCP session.
type sessionEntry struct {
	SessionID string     `json:"sessionID"`
	ExpiresAt time.Time  `json:"expiresAt"`
	Tools     []ToolInfo `json:"tools,omitempty"`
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
func loadAllSessions() (map[string]sessionEntry, error) {
	path, err := sessionCachePath()
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var sessions map[string]sessionEntry
	if err := json.Unmarshal(data, &sessions); err != nil {
		return nil, err
	}
	return sessions, nil
}

// saveAllSessions writes the session map to disk.
func saveAllSessions(sessions map[string]sessionEntry) error {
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

	entry, ok := sessions[endpoint]
	if !ok {
		return "", false
	}

	if time.Now().After(entry.ExpiresAt) {
		return "", false
	}

	return entry.SessionID, true
}

// SaveSession caches a session ID for the given endpoint with a 30-minute TTL.
// Best-effort: errors are silently ignored.
func SaveSession(endpoint, sessionID string) {
	sessionMu.Lock()
	defer sessionMu.Unlock()

	sessions, err := loadAllSessions()
	if err != nil {
		sessions = make(map[string]sessionEntry)
	}

	sessions[endpoint] = sessionEntry{
		SessionID: sessionID,
		ExpiresAt: time.Now().Add(sessionTTL),
	}

	_ = saveAllSessions(sessions)
}

// ClearSessions removes the session cache file entirely.
// Best-effort: errors are silently ignored.
func ClearSessions() {
	sessionMu.Lock()
	defer sessionMu.Unlock()
	clearSessionsLocked()
}

func clearSessionsLocked() {
	path, err := sessionCachePath()
	if err != nil {
		return
	}
	_ = os.Remove(path)
}

// ClearSession removes the cached session for a single endpoint.
// Best-effort: errors are silently ignored.
func ClearSession(endpoint string) {
	sessionMu.Lock()
	defer sessionMu.Unlock()

	sessions, err := loadAllSessions()
	if err != nil {
		return
	}
	if _, ok := sessions[endpoint]; !ok {
		return
	}
	delete(sessions, endpoint)
	if len(sessions) == 0 {
		clearSessionsLocked()
		return
	}
	_ = saveAllSessions(sessions)
}

// LoadTools returns cached tool schemas for the given endpoint if the session
// is valid. Returns nil if the session is expired or has no cached tools.
// Best-effort: errors return nil.
func LoadTools(endpoint string) []ToolInfo {
	sessionMu.Lock()
	defer sessionMu.Unlock()

	sessions, err := loadAllSessions()
	if err != nil {
		return nil
	}

	entry, ok := sessions[endpoint]
	if !ok || time.Now().After(entry.ExpiresAt) {
		return nil
	}

	return entry.Tools
}

// SaveTools updates the cached tools for an existing session entry.
// If no session exists for the endpoint, this is a no-op.
// Best-effort: errors are silently ignored.
func SaveTools(endpoint string, tools []ToolInfo) {
	sessionMu.Lock()
	defer sessionMu.Unlock()

	sessions, err := loadAllSessions()
	if err != nil {
		return
	}

	entry, ok := sessions[endpoint]
	if !ok || time.Now().After(entry.ExpiresAt) {
		return
	}

	entry.Tools = tools
	sessions[endpoint] = entry
	_ = saveAllSessions(sessions)
}
