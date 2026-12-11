package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/output"
)

// Work IQ has its own Entra resource, so its requests must carry the Work IQ
// token while gateway requests keep the agent365 token.
func TestNewMCPClientUsesWorkIQTokenForWorkIQEndpoint(t *testing.T) {
	var mu sync.Mutex
	seen := map[string]string{} // path -> bearer token
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			ID     int    `json:"id"`
			Method string `json:"method"`
		}
		_ = json.Unmarshal(body, &req)
		mu.Lock()
		seen[r.URL.Path] = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if req.Method == "initialize" {
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{}}`, req.ID)
			return
		}
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{"structuredContent":{"ok":true}}}`, req.ID)
	}))
	defer server.Close()
	t.Setenv("A365_ENDPOINT", server.URL+"/")
	t.Setenv("A365_WORKIQ_ENDPOINT", server.URL+"/"+config.WorkIQServer+"/")
	t.Setenv("HOME", t.TempDir())

	ctx := &Context{
		Ctx:                 context.Background(),
		TokenProvider:       func(context.Context) (string, error) { return "gateway-token", nil },
		WorkIQTokenProvider: func(context.Context) (string, error) { return "workiq-token", nil },
		Output:              output.NewFormatter("json"),
	}
	if _, err := ctx.CallToolData(config.Endpoint("workiq"), "ask", "ask", map[string]any{"question": "hi"}); err != nil {
		t.Fatalf("workiq call: %v", err)
	}
	if _, err := ctx.CallToolData(config.Endpoint("mail"), "GetMessage", "get message", map[string]any{}); err != nil {
		t.Fatalf("mail call: %v", err)
	}

	if got := seen["/"+config.WorkIQServer+"/"]; got != "workiq-token" {
		t.Errorf("Work IQ request token = %q, want workiq-token", got)
	}
	if got := seen["/mcp_MailTools/"]; got != "gateway-token" {
		t.Errorf("gateway request token = %q, want gateway-token", got)
	}
}

// With no sign-in at all, Work IQ asks for the regular login; a pinned
// A365_WORKIQ_CLIENT_ID needs the dedicated one.
func TestWorkIQTokensRequireSignIn(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("A365_WORKIQ_CLIENT_ID", "")
	ctx := &Context{Ctx: context.Background(), NoInput: true}
	if _, err := ctx.workIQTokens(context.Background()); err == nil || !strings.Contains(err.Error(), "'a365 auth login'") {
		t.Fatalf("err = %v, want a hint to run 'a365 auth login'", err)
	}

	t.Setenv("A365_WORKIQ_CLIENT_ID", "00000000-0000-0000-0000-000000000000")
	ctx = &Context{Ctx: context.Background(), NoInput: true}
	if _, err := ctx.workIQTokens(context.Background()); err == nil || !strings.Contains(err.Error(), "auth login --workiq") {
		t.Fatalf("err = %v, want a hint to run 'a365 auth login --workiq'", err)
	}
}

// The regular sign-in is tried first; when it fails the dedicated Work IQ
// sign-in is used, and later calls go straight to the source that worked.
func TestWorkIQSourceChainFallsBackAndSticks(t *testing.T) {
	var primaryCalls int
	provider := chainWorkIQSources([]workIQSource{
		{"primary", func(context.Context) (string, error) { primaryCalls++; return "", errors.New("consent required") }},
		{"workiq", func(context.Context) (string, error) { return "workiq-token", nil }},
	})
	for i := 0; i < 2; i++ {
		token, err := provider(context.Background())
		if err != nil || token != "workiq-token" {
			t.Fatalf("call %d: token=%q err=%v", i, token, err)
		}
	}
	if primaryCalls != 1 {
		t.Errorf("primary tried %d times, want 1 (stick with the working source)", primaryCalls)
	}

	failing := chainWorkIQSources([]workIQSource{
		{"primary", func(context.Context) (string, error) { return "", errors.New("consent required") }},
	})
	_, err := failing(context.Background())
	if err == nil || !strings.Contains(err.Error(), config.WorkIQScope) || !strings.Contains(err.Error(), "auth login --workiq") {
		t.Fatalf("err = %v, want the scope and the --workiq fallback hint", err)
	}
}
