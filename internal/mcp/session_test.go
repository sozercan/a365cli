package mcp

import (
	"encoding/json"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sozercan/a365cli/internal/config"
)

const server1, server2 = "https://example.com/mcp/server1/", "https://example.com/mcp/server2/"

func TestSessionCache(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	check := func(when, session1 string, tools1 int, session2 string, tools2 int) {
		t.Helper()
		if s1, s2 := LoadSession(server1), LoadSession(server2); s1 != session1 || s2 != session2 {
			t.Errorf("%s: sessions %q and %q, want %q and %q", when, s1, s2, session1, session2)
		}
		if t1, t2 := len(LoadTools(server1)), len(LoadTools(server2)); t1 != tools1 || t2 != tools2 {
			t.Errorf("%s: %d and %d tools, want %d and %d", when, t1, t2, tools1, tools2)
		}
	}
	ClearSessions() // nothing to clear is fine
	check("at first", "", 0, "", 0)
	SaveSession(server1, "session-1")
	SaveSession(server2, "session-2")
	SaveTools(server1, []ToolInfo{{Name: "a"}, {Name: "b"}})
	check("saved", "session-1", 2, "session-2", 0)
	SaveSession(server1, "session-3") // does not change what tools the server has
	check("new session", "session-3", 2, "session-2", 0)
	ClearSession(server1)
	check("one session cleared", "", 2, "session-2", 0)
	ClearSessions()
	check("all cleared", "", 0, "", 0)
}

func TestSessionCacheExpires(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	past := time.Now().Add(-time.Hour)
	if err := config.WriteFile(sessionFile, map[string]endpointCache{
		server1: {SessionID: "old", ExpiresAt: past, Tools: []ToolInfo{{Name: "old"}}, ToolsExpiresAt: past},
	}); err != nil {
		t.Fatal(err)
	}
	if session, tools := LoadSession(server1), LoadTools(server1); session != "" || tools != nil {
		t.Errorf("session %q and tools %v outlived their time", session, tools)
	}
	SaveSession(server2, "new")
	data, err := config.ReadFile(sessionFile)
	if err != nil {
		t.Fatal(err)
	}
	var kept map[string]endpointCache
	if err := json.Unmarshal(data, &kept); err != nil || len(kept) != 1 {
		t.Errorf("file keeps %v, %v; want only what is current", kept, err)
	}
}

func TestSessionCacheSurvivesCorruptFile(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, contents := range []any{"not a cache", nil} {
		if err := config.WriteFile(sessionFile, contents); err != nil {
			t.Fatal(err)
		}
		SaveSession(server1, "new")
		if got := LoadSession(server1); got != "new" {
			t.Errorf("after %v: session = %q", contents, got)
		}
	}
}

func TestBatchSessionsExpiresDuringProbe(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	synctest.Test(t, func(t *testing.T) {
		SaveSession(server1, "old")
		SaveTools(server1, []ToolInfo{{Name: "old"}})
		ctx, flush := BatchSessions(t.Context())
		if got := loadSession(ctx, server1); got != "old" {
			t.Fatalf("initial session = %q", got)
		}
		time.Sleep(cacheTTL / 2)
		cacheSession(ctx, server2, "new")
		time.Sleep(cacheTTL / 2)
		if got := loadSession(ctx, server1); got != "" {
			t.Errorf("late probe reused expired session %q", got)
		}
		flush()
		if LoadTools(server1) != nil || LoadSession(server2) != "new" {
			t.Error("expected only the new session to remain")
		}
		time.Sleep(cacheTTL / 2)
		if LoadSession(server2) != "" {
			t.Error("flush extended the session lifetime")
		}
	})
}

func TestBatchSessionsDefersToConcurrentChanges(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ctx, flush := BatchSessions(t.Context())
	cacheSession(ctx, server1, "pending")
	ClearSessions() // even a logout with no file invalidates pending sessions
	flush()
	if got := LoadSession(server1); got != "" {
		t.Errorf("session after logout = %q", got)
	}

	SaveSession(server1, "old")
	ctx, flush = BatchSessions(t.Context())
	cacheSession(ctx, server1, "pending")
	ClearSession(server1)
	if got := loadSession(ctx, server1); got != "" {
		t.Errorf("late probe reused cleared session %q", got)
	}
	flush()
	if got := LoadSession(server1); got != "" {
		t.Errorf("flush restored cleared session %q", got)
	}

	SaveSession(server1, "old")
	ctx, flush = BatchSessions(t.Context())
	cacheSession(ctx, server1, "")
	// Replace the file directly, as another CLI process would.
	expires := time.Now().Add(cacheTTL)
	if err := config.WriteFile(sessionFile, map[string]endpointCache{
		server1: {SessionID: "newer", ExpiresAt: expires, Tools: []ToolInfo{{Name: "newer"}}, ToolsExpiresAt: expires},
	}); err != nil {
		t.Fatal(err)
	}
	flush()
	if got, tools := LoadSession(server1), LoadTools(server1); got != "newer" || len(tools) != 1 || tools[0].Name != "newer" {
		t.Errorf("flush overwrote concurrent update: session %q, tools %v", got, tools)
	}
}
