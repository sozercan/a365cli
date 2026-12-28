package mcp

import (
	"bytes"
	"context"
	"encoding/json"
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
var sessionRevision uint64 // includes clears even when there was no file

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

func readSessionFile() ([]byte, bool) {
	data, err := config.ReadFile(sessionFile)
	if err != nil {
		return nil, os.IsNotExist(err) // a missing file is a cold cache
	}
	return data, true
}

func decodeEndpoints(data []byte) map[string]endpointCache {
	var endpoints map[string]endpointCache
	if json.Unmarshal(data, &endpoints) != nil || endpoints == nil {
		return map[string]endpointCache{}
	}
	return endpoints
}

func (e endpointCache) unexpired(now time.Time) endpointCache {
	if !now.Before(e.ExpiresAt) {
		e.SessionID, e.ExpiresAt = "", time.Time{}
	}
	if !now.Before(e.ToolsExpiresAt) {
		e.Tools, e.ToolsExpiresAt = nil, time.Time{}
	}
	return e
}

func loadEndpoint(endpoint string) endpointCache {
	sessionMu.Lock()
	defer sessionMu.Unlock()
	data, _ := readSessionFile()
	return decodeEndpoints(data)[endpoint].unexpired(time.Now())
}

func updateEndpoint(endpoint string, update func(*endpointCache)) {
	sessionMu.Lock()
	defer sessionMu.Unlock()
	data, _ := readSessionFile()
	endpoints := decodeEndpoints(data)
	entry := endpoints[endpoint]
	update(&entry)
	endpoints[endpoint] = entry
	writeEndpoints(endpoints)
}

func writeEndpoints(endpoints map[string]endpointCache) {
	sessionRevision++
	now := time.Now()
	for endpoint, e := range endpoints {
		e = e.unexpired(now)
		if e.SessionID == "" && len(e.Tools) == 0 {
			delete(endpoints, endpoint)
		} else {
			endpoints[endpoint] = e
		}
	}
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
	sessionRevision++
	if path, err := config.Path(sessionFile); err == nil {
		_ = os.Remove(path)
	}
}

type sessionBatchKey struct{}

type sessionBatch struct {
	endpoints map[string]endpointCache
	revision  uint64
	dirty     bool
}

// BatchSessions shares a cache snapshot across concurrent probes. Call flush
// once after they finish. If the cache changed, discard these best-effort
// updates rather than undo a logout or overwrite newer sessions or tools.
func BatchSessions(ctx context.Context) (context.Context, func()) {
	sessionMu.Lock()
	data, ok := readSessionFile()
	revision := sessionRevision
	sessionMu.Unlock()
	b := &sessionBatch{endpoints: decodeEndpoints(data), revision: revision}
	return context.WithValue(ctx, sessionBatchKey{}, b), func() {
		sessionMu.Lock()
		defer sessionMu.Unlock()
		if !ok || !b.dirty || b.revision != sessionRevision {
			return
		}
		// Other CLI processes do not share sessionRevision.
		current, ok := readSessionFile()
		if !ok || !bytes.Equal(data, current) {
			return
		}
		writeEndpoints(b.endpoints)
	}
}

func loadSession(ctx context.Context, endpoint string) string {
	b, _ := ctx.Value(sessionBatchKey{}).(*sessionBatch)
	if b == nil {
		return LoadSession(endpoint)
	}
	sessionMu.Lock()
	defer sessionMu.Unlock()
	if b.revision != sessionRevision {
		return ""
	}
	return b.endpoints[endpoint].unexpired(time.Now()).SessionID
}

func cacheSession(ctx context.Context, endpoint, id string) {
	b, _ := ctx.Value(sessionBatchKey{}).(*sessionBatch)
	if b == nil {
		if id == "" {
			ClearSession(endpoint)
		} else {
			SaveSession(endpoint, id)
		}
		return
	}
	sessionMu.Lock()
	defer sessionMu.Unlock()
	e := b.endpoints[endpoint]
	e.SessionID, e.ExpiresAt = id, time.Time{}
	if id != "" {
		e.ExpiresAt = time.Now().Add(cacheTTL)
	}
	b.endpoints[endpoint] = e
	b.dirty = true
}
