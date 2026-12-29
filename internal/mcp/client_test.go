package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// status is an HTTP status that a scripted server answers with, with its body
// after a space.
type status string

// scriptedServer answers tools/* requests with the given replies in turn, then
// the last one again: a status, or the "result" or "error" member of a JSON-RPC
// response. It returns a client whose retries do not wait, and what was sent.
func scriptedServer(t *testing.T, replies ...any) (client *Client, sent func() string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	var mu sync.Mutex
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer token" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		var req struct {
			ID     int    `json:"id"`
			Method string `json:"method"`
			Params struct {
				Cursor string `json:"cursor"`
			} `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		requests = append(requests, strings.TrimSpace(req.Method+" "+r.Header.Get("Mcp-Session-Id")+" "+req.Params.Cursor))
		if req.Method == "initialize" {
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("Mcp-Session-Id", "new")
			fmt.Fprintf(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":%d,\"result\":{}}\n\n", req.ID)
			return
		}
		reply := replies[0]
		if len(replies) > 1 {
			replies = replies[1:]
		}
		switch reply := reply.(type) {
		case status:
			code := 0
			fmt.Sscan(string(reply), &code) //nolint:errcheck // starts with a number
			http.Error(w, string(reply), code)
		case string:
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,%s}`, req.ID, reply)
		default: // drop the connection without a response
			conn, _, err := http.NewResponseController(w).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			conn.Close()
		}
	}))
	t.Cleanup(server.Close)
	client = NewClient(server.URL+"/", func(context.Context) (string, error) { return "token", nil }, 10*time.Second)
	client.retryBaseDelay = time.Millisecond
	return client, func() string {
		mu.Lock()
		defer mu.Unlock()
		return strings.Join(requests, ", ")
	}
}

func TestParseSSE(t *testing.T) {
	longText := strings.Repeat("x", 128<<10) // larger than the default scanner limit
	const progress = "event: message\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\"}\n\n"
	response := func(id int, text string) string {
		return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"result":{"content":[{"type":"text","text":%q}]}}`, id, text)
	}
	for name, tt := range map[string]struct {
		stream string
		want   string // "" for an error
	}{
		"an event":                  {"event: message\ndata: " + response(7, "ok") + "\n\n", "ok"},
		"a long data line":          {"data: " + response(7, longText) + "\n\n", longText},
		"no space after data:":      {"data:" + response(7, "ok") + "\n\n", "ok"},
		"no blank line at the end":  {"data: " + response(7, "ok"), "ok"},
		"several lines":             {"data: {\"id\":7,\ndata: \"result\":{\"content\":[{\"type\":\"text\",\"text\":\"ok\"}]}}\n\n", "ok"},
		"fields between its lines":  {"data: {\"id\":7,\n: comment\nid: 1\nretry: 5\ndata: \"result\":{\"content\":[{\"type\":\"text\",\"text\":\"ok\"}]}}\n\n", "ok"},
		"after a notification":      {progress + "data: " + response(7, "ok") + "\n\n", "ok"},
		"after a keep-alive":        {": ping\n\ndata: ping\n\ndata: " + response(7, "ok") + "\n\n", "ok"},
		"after another's response":  {"data: " + response(0, "wrong") + "\n\ndata: " + response(7, "ok") + "\n\n", "ok"},
		"only another's response":   {"data: " + response(0, "wrong") + "\n\n", ""},
		"a response that breaks up": {"data: " + response(7, "ok")[:30], ""},
		"nothing":                   {"", ""},
	} {
		resp, err := parseSSE(strings.NewReader(tt.stream), 7)
		if tt.want == "" {
			if err == nil {
				t.Errorf("%s: %+v, want an error", name, resp)
			}
			continue
		}
		if err != nil || resp.Result.Content[0].Text != tt.want {
			t.Errorf("%s: %+v, %v; want %q", name, resp, err, tt.want)
		}
	}
	resp, err := parseSSE(strings.NewReader(`data: {"id":7,"error":{"code":-32600,"message":"Invalid Request"}}`), 7)
	if err != nil || resp.Error == nil || resp.Error.Code != -32600 || resp.Error.Error() != "Invalid Request" {
		t.Errorf("error response = %+v, %v", resp, err)
	}
}

func BenchmarkParseSSE(b *testing.B) {
	snap, err := LoadSnapshot("../../testdata/mcp-tools.json")
	if err != nil {
		b.Fatal(err)
	}
	for name, result := range map[string]Result{
		"tiny":  {Content: []Content{{Type: "text", Text: "ok"}}},
		"teams": {Tools: snap["teams"].Tools},
		"3MiB":  {Content: []Content{{Type: "text", Text: strings.Repeat("x", 3<<20)}}},
	} {
		b.Run(name, func(b *testing.B) {
			body, err := json.Marshal(jsonRPCResponse{JSONRPC: "2.0", ID: 7, Result: &result})
			if err != nil {
				b.Fatal(err)
			}
			stream := "data: " + string(body) + "\n\n"
			b.ReportAllocs()
			for b.Loop() {
				if _, err := parseSSE(strings.NewReader(stream), 7); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// What each call sends, over failures that may and may not be repeated.
func TestClientRetries(t *testing.T) {
	const ok = `"result":{"content":[{"type":"text","text":"ok"}]}`
	call := func(c *Client) error { _, err := c.CallTool(t.Context(), "SendEmail", nil); return err }
	list := func(c *Client) error { _, err := c.ListTools(t.Context()); return err }
	for name, tt := range map[string]struct {
		request func(*Client) error
		replies []any
		want    string // what was sent
		wantErr string
	}{
		"a call":                   {call, []any{ok}, "tools/call old", ""},
		"a bad request":            {call, []any{status("400 bad request")}, "tools/call old", "HTTP 400"},
		"a call that is throttled": {call, []any{status("429 throttled"), ok}, "tools/call old, tools/call old", ""},
		"throttled for good":       {call, []any{status("429 throttled")}, "tools/call old, tools/call old, tools/call old", "HTTP 429"},
		// The tool may have run before these, so its call is not repeated.
		"a call, 502":         {call, []any{status("502 bad gateway")}, "tools/call old", "HTTP 502"},
		"a call, 503":         {call, []any{status("503 upstream session unavailable")}, "tools/call old", "HTTP 503"},
		"a call, 504":         {call, []any{status("504 timeout")}, "tools/call old", "HTTP 504"},
		"a call, cut off":     {call, []any{nil}, "tools/call old", "HTTP request"},
		"a list, 502":         {list, []any{status("502 bad gateway"), `"result":{}`}, "tools/list old, tools/list old", ""},
		"a list, cut off":     {list, []any{nil}, "tools/list old, tools/list old, tools/list old", "HTTP request"},
		"credentials expired": {call, []any{status("401 unauthorized"), ok}, "tools/call old, initialize, tools/call new", ""},
		"a call, session gone": {
			call, []any{status("404 Session not found"), ok}, "tools/call old, initialize, tools/call new", "",
		},
		"a list, session gone": {
			list, []any{`"error":{"code":-32000,"message":"Invalid session"}`, `"result":{}`}, "tools/list old, initialize, tools/list new", "",
		},
		"session gone again":   {call, []any{status("401 unauthorized")}, "tools/call old, initialize, tools/call new", "HTTP 401"},
		"an error in the call": {call, []any{`"error":{"code":-32600,"message":"Invalid request"}`}, "tools/call old", "Invalid request"},
		"neither":              {call, []any{`"result":null`}, "tools/call old", "empty response"},
	} {
		t.Run(name, func(t *testing.T) {
			client, sent := scriptedServer(t, tt.replies...)
			client.sessionID = "old"
			err := tt.request(client)
			if (err == nil) != (tt.wantErr == "") || err != nil && !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("err = %v, want %q", err, tt.wantErr)
			}
			if got := sent(); got != tt.want {
				t.Errorf("sent %s; want %s", got, tt.want)
			}
		})
	}
}

func TestIsTransient(t *testing.T) {
	dial := &net.OpError{Op: "dial", Err: errors.New("connection refused")}
	read := &net.OpError{Op: "read", Err: errors.New("connection reset")}
	for _, tt := range []struct {
		err        error
		idempotent bool
		want       bool
	}{
		{dial, false, true}, {&net.DNSError{}, false, true}, {read, false, false}, {read, true, true}, {errAuthenticatedRedirect, true, false},
	} {
		if got := isTransient(tt.err, tt.idempotent); got != tt.want {
			t.Errorf("isTransient(%v, %v) = %v", tt.err, tt.idempotent, got)
		}
	}
}

// A 429 says how long to wait.
func TestRetryAfter(t *testing.T) {
	resp := func(code int, after string) *http.Response {
		w := httptest.NewRecorder()
		w.Header().Set("Retry-After", after)
		w.WriteHeader(code)
		return w.Result()
	}
	for _, tt := range []struct {
		code  int
		after string
		want  time.Duration
	}{{429, "7", 7 * time.Second}, {429, "soon", 0}, {503, "7", 0}} {
		_, err := (&Client{errorBodyWait: time.Second}).check(resp(tt.code, tt.after), nil) //nolint:bodyclose // a recorder's
		if httpErr, ok := errors.AsType[*HTTPStatusError](err); !ok || httpErr.retryAfter != tt.want {
			t.Errorf("%d, Retry-After %q: %+v, want %v", tt.code, tt.after, err, tt.want)
		}
	}
}

func TestInitializeUsesCachedSession(t *testing.T) {
	client, sent := scriptedServer(t, `"result":{}`)
	for range 2 {
		next := NewClient(client.endpoint, client.tokens, 0)
		if err := next.Initialize(t.Context()); err != nil || next.sessionID != "new" {
			t.Fatalf("session = %q, %v", next.sessionID, err)
		}
	}
	if got := sent(); got != "initialize" {
		t.Errorf("sent %s, want one handshake", got)
	}
}

func TestListToolsCached(t *testing.T) {
	client, sent := scriptedServer(t, `"result":{"tools":[{"name":"ListChats"}]}`)
	for range 2 {
		if tools, err := client.ListToolsCached(t.Context()); err != nil || len(tools) != 1 || tools[0].Name != "ListChats" {
			t.Fatalf("tools = %v, %v", tools, err)
		}
	}
	if got := sent(); got != "tools/list" {
		t.Errorf("sent %s, want one request", got)
	}
}

// tools/list must follow nextCursor; otherwise later-page tools look removed.
func TestListToolsFollowsNextCursor(t *testing.T) {
	client, sent := scriptedServer(t, `"result":{"tools":[{"name":"a"}],"nextCursor":"page2"}`, `"result":{"tools":[{"name":"b"}]}`)
	tools, err := client.ListTools(t.Context())
	if err != nil || len(tools) != 2 || tools[1].Name != "b" || sent() != "tools/list, tools/list  page2" {
		t.Errorf("tools = %+v, %v after %q", tools, err, sent())
	}
	client, _ = scriptedServer(t, `"result":{"tools":[{"name":"a"}],"nextCursor":"same"}`)
	if _, err := client.ListTools(t.Context()); err == nil || !strings.Contains(err.Error(), "pagination") {
		t.Errorf("err = %v, want a repeated cursor noticed", err)
	}
}

func TestTokenError(t *testing.T) {
	client := NewClient("http://localhost/", func(context.Context) (string, error) { return "", errors.New("token expired") }, 0)
	if _, err := client.CallTool(t.Context(), "ListChats", nil); err == nil || !strings.Contains(err.Error(), "token expired") {
		t.Errorf("err = %v", err)
	}
	client = NewClient("http://example.com/", func(context.Context) (string, error) { t.Error("asked for a token"); return "", nil }, 0)
	if _, err := client.CallTool(t.Context(), "ListChats", nil); err == nil || !strings.Contains(err.Error(), "must use https") {
		t.Errorf("plaintext endpoint: err = %v", err)
	}
}

func TestResponseHeaderTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(100 * time.Millisecond)
		fmt.Fprint(w, `{"jsonrpc":"2.0","id":1,"result":{}}`)
	}))
	defer server.Close()
	for timeout, wantErr := range map[time.Duration]bool{20 * time.Millisecond: true, 5 * time.Second: false} {
		client := NewClient(server.URL, func(context.Context) (string, error) { return "token", nil }, timeout)
		client.maxRetries = 0
		if _, err := client.sendOnce(t.Context(), "tools/list", nil); (err != nil) != wantErr {
			t.Errorf("timeout %v: err = %v", timeout, err)
		}
	}
}

// Calls share a connection, but none waits for a server that keeps its response
// open after sending the result.
func TestConnectionReuse(t *testing.T) {
	for held, want := range map[bool]int32{false: 1, true: 3} {
		var connections atomic.Int32
		done := make(chan struct{})
		server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req jsonRPCRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Error(err)
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{}}`+"\n", req.ID)
			_ = http.NewResponseController(w).Flush() // so that its length is not known
			if held {
				<-done
			}
		}))
		server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
			if state == http.StateNew {
				connections.Add(1)
			}
		}
		server.Start()
		client := NewClient(server.URL, func(context.Context) (string, error) { return "token", nil }, 0)
		result := make(chan error, 1)
		go func() {
			for range 3 {
				if _, err := client.sendOnce(t.Context(), "tools/list", nil); err != nil {
					result <- err
					return
				}
			}
			result <- nil
		}()
		select {
		case err := <-result:
			if err != nil || connections.Load() != want {
				t.Errorf("held open %v: %d connections, %v; want %d", held, connections.Load(), err, want)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("held open %v: the call hangs", held)
		}
		close(done)
		server.Close()
	}
}

// An error is retried or reported with what it says, even if the server never
// ends its response.
func TestErrorResponseHeldOpen(t *testing.T) {
	done := make(chan struct{})
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusTooManyRequests)
		fmt.Fprint(w, "slow down")
		_ = http.NewResponseController(w).Flush()
		<-done
	}))
	defer server.Close()
	defer close(done)
	client := NewClient(server.URL, func(context.Context) (string, error) { return "token", nil }, 0)
	client.retryBaseDelay, client.errorBodyWait = time.Millisecond, 50*time.Millisecond
	result := make(chan error, 1)
	go func() { _, err := client.sendOnce(t.Context(), "tools/call", nil); result <- err }()
	select {
	case err := <-result:
		if err == nil || err.Error() != "HTTP 429: slow down" || requests.Load() != 3 {
			t.Errorf("err = %v after %d requests, want what the server said after 3", err, requests.Load())
		}
	case <-time.After(5 * time.Second):
		t.Errorf("the call hangs after %d request(s)", requests.Load())
	}
}

func TestClientRejectsAuthenticatedRedirect(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("the redirect target received the authenticated request")
	}))
	defer target.Close()
	redirects := 0
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirects++
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	client := NewClient(redirect.URL, func(context.Context) (string, error) { return "token", nil }, 0)
	_, err := client.sendOnce(t.Context(), "initialize", nil)
	if !errors.Is(err, errAuthenticatedRedirect) || strings.Contains(err.Error(), target.URL) || redirects != 1 {
		t.Errorf("err = %v after %d requests, want one refused without naming the target", err, redirects)
	}
}

func BenchmarkListTools(b *testing.B) {
	snap, err := LoadSnapshot("../../testdata/mcp-tools.json")
	if err != nil {
		b.Fatal(err)
	}
	tools := snap["teams"].Tools
	result, err := json.Marshal(Result{Tools: tools})
	if err != nil {
		b.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req jsonRPCRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			b.Error(err)
			return
		}
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":%s}`, req.ID, result)
	}))
	defer server.Close()
	client := NewClient(server.URL, func(context.Context) (string, error) { return "token", nil }, 0)
	b.ReportAllocs()
	for b.Loop() {
		if got, err := client.ListTools(b.Context()); err != nil || len(got) != len(tools) {
			b.Fatalf("got %d tools, %v; want %d", len(got), err, len(tools))
		}
	}
}

// Logs show requests and retries, but not the tenant.
func TestLog(t *testing.T) {
	client, _ := scriptedServer(t, status("502 bad gateway"), `"error":{"message":"Invalid session"}`, `"result":{"tools":[{"name":"ListChats"}]}`)
	SaveSession(client.endpoint, "old")
	var log strings.Builder
	client.Log = func(format string, args ...any) { fmt.Fprintf(&log, format+"\n", args...) }
	if err := client.Initialize(t.Context()); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := client.ListToolsCached(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []string{
		"reusing cached session", ">>> MCP tools/list", "retrying request (attempt 1/2)",
		`"message": "Invalid session"`, "session invalid, re-initializing", ">>> MCP initialize",
		"<<< MCP response\n{\n  \"jsonrpc\": \"2.0\"", `"name": "ListChats"`, "reusing cached tools",
	} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("log lacks %q:\n%s", want, log.String())
		}
	}
	const servers = "https://agent365.svc.cloud.microsoft/agents/tenants/"
	if got := endpointForLog(servers + "22222222-2222-2222-2222-222222222222/servers/mcp_MailTools?debug=value#fragment"); got != servers+"tenant-redacted/servers/mcp_MailTools" {
		t.Errorf("endpointForLog() = %q", got)
	}
}

func TestGet(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer token" {
			t.Errorf("%s with %q", r.Method, r.Header.Get("Authorization"))
		}
		fmt.Fprint(w, "catalog")
	}))
	defer server.Close()
	body, err := NewClient(server.URL, func(context.Context) (string, error) { return "token", nil }, 0).Get(t.Context())
	if err != nil || string(body) != "catalog" {
		t.Errorf("Get() = %q, %v", body, err)
	}
}
