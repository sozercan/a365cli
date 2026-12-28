// Package mcp speaks the Model Context Protocol to agent365's servers.
package mcp

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/version"
)

// TokenProvider returns a bearer token for authorization.
type TokenProvider func(ctx context.Context) (string, error)

var errAuthenticatedRedirect = errors.New("refusing MCP redirect after authorization")

// Client is a lightweight MCP JSON-RPC client that speaks HTTP+SSE to one
// server. It is not safe for concurrent use.
type Client struct {
	// Log is given request and response details for debugging.
	Log func(format string, args ...any)

	endpoint       string
	tokens         TokenProvider
	http           *http.Client
	timeout        time.Duration
	sessionID      string
	initialized    bool
	lastID         int
	maxRetries     int
	retryBaseDelay time.Duration
	errorBodyWait  time.Duration // how long an error response may take to say what is wrong
}

// NewClient creates an MCP client for the given endpoint. responseHeaderTimeout
// bounds how long a response may take to start (0 waits indefinitely).
func NewClient(endpoint string, tokens TokenProvider, responseHeaderTimeout time.Duration) *Client {
	return &Client{
		Log:      func(string, ...any) {},
		endpoint: endpoint,
		tokens:   tokens,
		timeout:  responseHeaderTimeout,
		http: &http.Client{
			Transport: &http.Transport{
				ForceAttemptHTTP2:     true, // custom DialContext disables automatic negotiation
				DialContext:           (&net.Dialer{Timeout: 30 * time.Second}).DialContext,
				TLSHandshakeTimeout:   10 * time.Second,
				IdleConnTimeout:       30 * time.Second,
				ResponseHeaderTimeout: responseHeaderTimeout,
			},
			CheckRedirect: func(*http.Request, []*http.Request) error { return errAuthenticatedRedirect },
		},
		maxRetries:     2,
		retryBaseDelay: time.Second,
		errorBodyWait:  5 * time.Second,
	}
}

var tenantSegment = regexp.MustCompile(`/tenants/[^/]*`)

func endpointForLog(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "<invalid endpoint>"
	}
	return (&url.URL{Scheme: u.Scheme, Host: u.Host, Path: tenantSegment.ReplaceAllString(u.Path, "/tenants/tenant-redacted")}).String()
}

// Initialize performs the MCP handshake, unless the client did so already or a
// session with this endpoint is cached.
func (c *Client) Initialize(ctx context.Context) error {
	if c.initialized {
		return nil
	}
	if sid := LoadSession(c.endpoint); sid != "" {
		c.sessionID, c.initialized = sid, true
		c.Log("--- MCP reusing cached session for %s", endpointForLog(c.endpoint))
		return nil
	}
	return c.handshake(ctx)
}

func (c *Client) handshake(ctx context.Context) error {
	_, err := c.sendOnce(ctx, "initialize", map[string]any{
		"protocolVersion": "2024-11-05",
		"clientInfo":      map[string]any{"name": "a365", "version": version.Version},
		"capabilities":    map[string]any{},
	})
	if err != nil {
		return fmt.Errorf("initialize: %w", err)
	}
	c.initialized = true
	if c.sessionID != "" {
		SaveSession(c.endpoint, c.sessionID)
	}
	return nil
}

// CallTool invokes a named MCP tool. A tool that ran but failed is a *ToolError.
func (c *Client) CallTool(ctx context.Context, name string, args map[string]any) (*Result, error) {
	params := map[string]any{"name": name}
	if len(args) > 0 {
		params["arguments"] = args
	}
	result, err := c.send(ctx, "tools/call", params)
	if err != nil {
		return nil, err
	}
	return result, toolCallError(name, result)
}

// maxToolListPages bounds tools/list pagination against a misbehaving server.
const maxToolListPages = 100

// ListTools returns the server's complete tool catalog.
func (c *Client) ListTools(ctx context.Context) ([]ToolInfo, error) {
	var tools []ToolInfo
	seen := map[string]bool{"": true}
	var params any
	for page := 1; ; page++ {
		result, err := c.send(ctx, "tools/list", params)
		if err != nil {
			return nil, err
		}
		tools = append(tools, result.Tools...)
		if result.NextCursor == "" {
			return tools, nil
		}
		if seen[result.NextCursor] || page >= maxToolListPages {
			return nil, fmt.Errorf("tools/list: pagination did not end after %d page(s)", page)
		}
		seen[result.NextCursor] = true
		params = map[string]any{"cursor": result.NextCursor}
	}
}

// ListToolsCached returns the cached tool catalog if it is fresh, else fetches
// and caches it.
func (c *Client) ListToolsCached(ctx context.Context) ([]ToolInfo, error) {
	if tools := LoadTools(c.endpoint); len(tools) > 0 {
		c.Log("--- MCP reusing cached tools for %s", endpointForLog(c.endpoint))
		return tools, nil
	}
	tools, err := c.ListTools(ctx)
	if err == nil {
		SaveTools(c.endpoint, tools)
	}
	return tools, err
}

// send makes a request. If the server rejects the session, it starts a new one
// and sends once more: a rejected request was not processed, so that is safe.
func (c *Client) send(ctx context.Context, method string, params any) (*Result, error) {
	result, err := c.sendOnce(ctx, method, params)
	if !isSessionError(err) {
		return result, err
	}
	c.Log("--- MCP session invalid, re-initializing for %s", endpointForLog(c.endpoint))
	c.sessionID = ""
	ClearSession(c.endpoint)
	if err := c.handshake(ctx); err != nil {
		return nil, err
	}
	return c.sendOnce(ctx, method, params)
}

// isSessionError reports whether the server rejected a request because of its
// session or credentials, before processing it, so re-initializing and
// resending is safe even for tools/call. Only statuses that cannot follow
// execution qualify: 401/403 (credentials) and 400/404 whose body mentions the
// session (the MCP response to a missing or unknown Mcp-Session-Id), plus a
// JSON-RPC session error. Other failures that merely mention a session, such
// as a 503 from an upstream service, are not retried.
func isSessionError(err error) bool {
	mentionsSession := func(s string) bool { return strings.Contains(strings.ToLower(s), "session") }
	if httpErr, ok := errors.AsType[*HTTPStatusError](err); ok {
		switch httpErr.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			return true
		case http.StatusBadRequest, http.StatusNotFound:
			return mentionsSession(httpErr.Body)
		}
	}
	rpcErr, ok := errors.AsType[*RPCError](err)
	return ok && mentionsSession(rpcErr.Message)
}

// HTTPStatusError reports a non-200 response from the MCP server.
type HTTPStatusError struct {
	StatusCode int
	Body       string

	retryAfter time.Duration // how long a 429 asks to wait, if it says
}

func (e *HTTPStatusError) Error() string { return fmt.Sprintf("HTTP %d: %s", e.StatusCode, e.Body) }

// sendOnce makes a request in the current session.
func (c *Client) sendOnce(ctx context.Context, method string, params any) (*Result, error) {
	c.lastID++
	id := c.lastID
	body, err := json.Marshal(jsonRPCRequest{JSONRPC: "2.0", ID: id, Method: method, Params: params})
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}
	c.Log(">>> MCP %s %s (response-header-timeout=%s)\n%s", method, endpointForLog(c.endpoint), c.timeout, body)
	// A tool may have side effects, so its call is not repeated blindly.
	resp, err := c.exchange(ctx, http.MethodPost, body, method != "tools/call")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	rpc := &jsonRPCResponse{}
	if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		rpc, err = parseSSE(resp.Body, id)
	} else {
		err = json.NewDecoder(resp.Body).Decode(rpc)
		// HTTP/1 needs EOF for reuse. On HTTP/2, Close ends just this stream.
		if resp.ProtoMajor != 2 {
			readFor(100*time.Millisecond, resp.Body)
		}
	}
	if err != nil {
		return nil, err
	}
	text, _ := json.MarshalIndent(rpc, "", "  ")
	c.Log("<<< MCP response\n%s", text)
	switch {
	case rpc.Error != nil:
		return nil, rpc.Error
	case rpc.Result == nil:
		return nil, errors.New("empty response")
	default:
		return rpc.Result, nil
	}
}

// Get fetches the client's endpoint, which is then a plain resource.
func (c *Client) Get(ctx context.Context) ([]byte, error) {
	resp, err := c.exchange(ctx, http.MethodGet, nil, true)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

// exchange sends an authorized request, repeating it with exponential backoff
// while its failure is transient. Any response but a 200 is an error.
func (c *Client) exchange(ctx context.Context, method string, body []byte, idempotent bool) (*http.Response, error) {
	if err := config.ValidateEndpointURL(c.endpoint); err != nil {
		return nil, fmt.Errorf("invalid endpoint %q: %w", endpointForLog(c.endpoint), err)
	}
	token, err := c.tokens(ctx)
	if err != nil {
		return nil, fmt.Errorf("get token: %w", err)
	}
	header := http.Header{}
	header.Set("Content-Type", "application/json")
	header.Set("Accept", "application/json, text/event-stream")
	header.Set("User-Agent", "a365/"+version.Version+" (Go)")
	header.Set("Authorization", "Bearer "+token)
	if c.sessionID != "" {
		header.Set("Mcp-Session-Id", c.sessionID)
	}
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, method, c.endpoint, bytes.NewReader(body))
		if err != nil {
			return nil, fmt.Errorf("create request: %w", err)
		}
		if !idempotent && req.URL.Scheme == "https" {
			req = preventHTTP2Replay(req)
		}
		req.Header = header
		resp, err := c.check(c.http.Do(req))
		if err == nil || attempt == c.maxRetries || !isTransient(err, idempotent) {
			return resp, err
		}
		delay := c.retryBaseDelay << attempt
		if httpErr, ok := errors.AsType[*HTTPStatusError](err); ok {
			delay = cmp.Or(httpErr.retryAfter, delay)
		}
		c.Log("retrying request (attempt %d/%d) after %v...", attempt+1, c.maxRetries, delay)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(delay):
		}
	}
}

// Go 1.26's HTTP/2 transport can replay a POST on a peer PROTOCOL_ERROR
// even after the server read it. Keep GetBody for HTTP/1, where the transport
// can safely retry if it wrote nothing to a stale connection.
func preventHTTP2Replay(req *http.Request) *http.Request {
	var http1 atomic.Bool
	trace := &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) {
		conn, ok := info.Conn.(*tls.Conn)
		http1.Store(ok && conn.ConnectionState().NegotiatedProtocol != "h2")
	}}
	getBody := req.GetBody
	req.GetBody = func() (io.ReadCloser, error) {
		if !http1.Load() {
			return nil, errors.New("refusing to replay MCP tool call over HTTP/2")
		}
		return getBody()
	}
	return req.WithContext(httptrace.WithClientTrace(req.Context(), trace))
}

// check turns the outcome of a request into a 200 response or an error.
func (c *Client) check(resp *http.Response, err error) (*http.Response, error) {
	if urlErr, ok := errors.AsType[*url.Error](err); ok {
		err = urlErr.Err // without the endpoint, which names the tenant
	}
	if err != nil {
		return nil, fmt.Errorf("HTTP request: %w", err)
	}
	c.sessionID = cmp.Or(resp.Header.Get("Mcp-Session-Id"), c.sessionID)
	if resp.StatusCode == http.StatusOK {
		return resp, nil
	}
	defer resp.Body.Close()
	text := readFor(c.errorBodyWait, resp.Body)
	statusErr := &HTTPStatusError{StatusCode: resp.StatusCode, Body: string(text)}
	if secs, _ := strconv.Atoi(resp.Header.Get("Retry-After")); secs > 0 && resp.StatusCode == http.StatusTooManyRequests {
		statusErr.retryAfter = time.Duration(secs) * time.Second
	}
	return nil, statusErr
}

// readFor reads the rest of a body, or what has arrived of it after a while: a
// server may keep it open.
func readFor(wait time.Duration, body io.ReadCloser) []byte {
	giveUp := time.AfterFunc(wait, func() { body.Close() })
	defer giveUp.Stop()
	data, _ := io.ReadAll(body)
	return data
}

// isTransient reports whether a failed request may be sent again. One that is
// not idempotent may only when the server cannot have run it: it was refused
// with 429, or the connection was never made. A 502, 503, or 504 from a gateway
// can arrive after the tool already ran.
func isTransient(err error, idempotent bool) bool {
	if httpErr, ok := errors.AsType[*HTTPStatusError](err); ok {
		switch httpErr.StatusCode {
		case http.StatusTooManyRequests:
			return true
		case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
			return idempotent
		}
		return false
	}
	_, unresolved := errors.AsType[*net.DNSError](err)
	opErr, _ := errors.AsType[*net.OpError](err)
	neverSent := unresolved || opErr != nil && opErr.Op == "dial"
	return (idempotent || neverSent) && !errors.Is(err, errAuthenticatedRedirect)
}

// parseSSE reads an SSE stream up to the response to the given request,
// skipping keep-alives, notifications, and responses to others.
func parseSSE(r io.Reader, id int) (*jsonRPCResponse, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 1<<20), 10<<20)
	var event []byte
	for more := true; more; {
		more = scanner.Scan()
		line := scanner.Bytes()
		if data, isData := bytes.CutPrefix(line, []byte("data:")); isData {
			event = append(append(event, data...), '\n')
			continue
		}
		if len(line) > 0 {
			continue // another field of the event, or a comment
		}
		// A blank line, or the end of the stream, ends the event.
		resp := &jsonRPCResponse{}
		if json.Unmarshal(event, resp) == nil && resp.ID == id && (resp.Result != nil || resp.Error != nil) {
			return resp, nil //nolint:nilerr // the error is nil here; others are of events to skip
		}
		event = nil
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read SSE: %w", err)
	}
	return nil, fmt.Errorf("no MCP response for request %d in SSE stream", id)
}
