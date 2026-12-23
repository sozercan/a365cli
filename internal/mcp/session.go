package mcp

import (
	"encoding/json"
	"maps"
	"os"
	"sync"
	"time"

	"github.com/sozercan/a365cli/internal/config"
)

const (
	sessionFile = "sessions.json"
	cacheTTL    = 30 * time.Minute
)

// Concurrent probes share one file. Hold the lock across each entire
// read-modify-write, not across network requests or between CLI processes.
var sessionMu sync.Mutex

// endpointCache is what is cached about one endpoint. Its session and its tool
// catalog are independent: a server need not issue a session, and a new
// session does not change the tools.
//
// The cache is best-effort: whatever cannot be read or written is not cached.
type endpointCache struct {
	SessionID      string     `json:"sessionID,omitempty"`
	ExpiresAt      time.Time  `json:"expiresAt,omitzero"`
	Tools          []ToolInfo `json:"tools,omitempty"`
	ToolsExpiresAt time.Time  `json:"toolsExpiresAt,omitzero"`
}

// loadEndpoints reads the cache, without what has expired.
func loadEndpoints() map[string]endpointCache {
	endpoints := map[string]endpointCache{}
	data, err := config.ReadFile(sessionFile)
	if err != nil || json.Unmarshal(data, &endpoints) != nil || endpoints == nil {
		return map[string]endpointCache{}
	}
	now := time.Now()
	for endpoint, e := range endpoints {
		if !now.Before(e.ExpiresAt) {
			e.SessionID, e.ExpiresAt = "", time.Time{}
		}
		if !now.Before(e.ToolsExpiresAt) {
			e.Tools, e.ToolsExpiresAt = nil, time.Time{}
		}
		endpoints[endpoint] = e
	}
	return endpoints
}

func loadEndpoint(endpoint string) endpointCache {
	sessionMu.Lock()
	defer sessionMu.Unlock()
	return loadEndpoints()[endpoint]
}

func updateEndpoint(endpoint string, update func(*endpointCache)) {
	sessionMu.Lock()
	defer sessionMu.Unlock()
	endpoints := loadEndpoints()
	entry := endpoints[endpoint]
	update(&entry)
	endpoints[endpoint] = entry
	maps.DeleteFunc(endpoints, func(_ string, e endpointCache) bool { return e.SessionID == "" && len(e.Tools) == 0 })
	_ = config.WriteFile(sessionFile, endpoints)
}

// LoadSession returns the cached session ID for an endpoint, or "".
func LoadSession(endpoint string) string { return loadEndpoint(endpoint).SessionID }

// SaveSession caches a session ID for an endpoint.
func SaveSession(endpoint, sessionID string) {
	updateEndpoint(endpoint, func(e *endpointCache) { e.SessionID, e.ExpiresAt = sessionID, time.Now().Add(cacheTTL) })
}

// ClearSession removes the cached session for an endpoint, keeping its tools.
func ClearSession(endpoint string) {
	updateEndpoint(endpoint, func(e *endpointCache) { e.SessionID, e.ExpiresAt = "", time.Time{} })
}

// LoadTools returns the cached tool catalog for an endpoint, or nil.
func LoadTools(endpoint string) []ToolInfo { return loadEndpoint(endpoint).Tools }

// SaveTools caches the tool catalog for an endpoint.
func SaveTools(endpoint string, tools []ToolInfo) {
	updateEndpoint(endpoint, func(e *endpointCache) { e.Tools, e.ToolsExpiresAt = tools, time.Now().Add(cacheTTL) })
}

// ClearSessions removes every cached session and tool catalog.
func ClearSessions() {
	sessionMu.Lock()
	defer sessionMu.Unlock()
	if path, err := config.Path(sessionFile); err == nil {
		_ = os.Remove(path)
	}
}
