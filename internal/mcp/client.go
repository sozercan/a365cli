package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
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

// VerboseLogger is called with request/response details when verbose mode is on.
type VerboseLogger func(format string, args ...any)

// Client is a lightweight MCP JSON-RPC client that speaks HTTP+SSE to agent365.
type Client struct {
	endpoint              string
	tokenProvider         TokenProvider
	httpClient            *http.Client
	responseHeaderTimeout time.Duration
	sessionID             string
	nextID                atomic.Int64
	verbose               VerboseLogger
	maxRetries            int
	retryBaseDelay        time.Duration
}

// NewClient creates a new MCP client for the given endpoint.
func NewClient(endpoint string, tokenProvider TokenProvider) *Client {
	responseHeaderTimeout := config.MCPResponseHeaderTimeout(serviceNameFromEndpoint(endpoint))

	return &Client{
		endpoint:              endpoint,
		tokenProvider:         tokenProvider,
		responseHeaderTimeout: responseHeaderTimeout,
		httpClient: &http.Client{
			Transport: &http.Transport{
				DialContext:           (&net.Dialer{Timeout: 30 * time.Second}).DialContext,
				TLSHandshakeTimeout:   10 * time.Second,
				ResponseHeaderTimeout: responseHeaderTimeout,
			},
			CheckRedirect: func(_ *http.Request, via []*http.Request) error {
				if len(via) > 0 {
					return errAuthenticatedRedirect
				}
				return nil
			},
		},
		maxRetries:     2,
		retryBaseDelay: time.Second,
	}
}

func endpointForLog(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "<invalid endpoint>"
	}

	parts := strings.Split(u.Path, "/")
	for i := 0; i+1 < len(parts); i++ {
		if parts[i] == "tenants" {
			parts[i+1] = "tenant-redacted"
			break
		}
	}
	u.Path = strings.Join(parts, "/")
	u.RawPath = ""
	u.RawQuery = ""
	u.Fragment = ""
	u.User = nil
	return u.String()
}

func serviceNameFromEndpoint(endpoint string) string {
	trimmed := strings.TrimSuffix(endpoint, "/")
	if trimmed == "" {
		return ""
	}

	lastSlash := strings.LastIndex(trimmed, "/")
	serverName := trimmed
	if lastSlash >= 0 {
		serverName = trimmed[lastSlash+1:]
	}

	for service, knownServerName := range config.Servers {
		if knownServerName == serverName {
			return service
		}
	}

	return ""
}

// SetVerbose enables verbose logging of MCP requests and responses.
func (c *Client) SetVerbose(logger VerboseLogger) {
	c.verbose = logger
}

func (c *Client) logf(format string, args ...any) {
	if c.verbose != nil {
		c.verbose(format, args...)
	}
}

func (c *Client) nextRequestID() int {
	return int(c.nextID.Add(1))
}

// Initialize performs the MCP initialize handshake and stores the session ID.
// If a valid cached session exists for this endpoint, the handshake is skipped.
func (c *Client) Initialize(ctx context.Context) error {
	// Try to reuse a cached session (best-effort).
	if sid, ok := LoadSession(c.endpoint); ok {
		c.sessionID = sid
		c.logf("--- MCP reusing cached session for %s", endpointForLog(c.endpoint))
		return nil
	}

	if err := c.doInitialize(ctx); err != nil {
		return err
	}

	// Cache the session for future invocations (best-effort).
	if c.sessionID != "" {
		SaveSession(c.endpoint, c.sessionID)
	}

	return nil
}

// doInitialize performs the raw MCP initialize handshake.
func (c *Client) doInitialize(ctx context.Context) error {
	params := InitializeParams{
		ProtocolVersion: "2024-11-05",
		ClientInfo: ClientInfo{
			Name:    "a365",
			Version: version.Version,
		},
	}

	req := JSONRPCRequest{
		JSONRPC: "2.0",
		ID:      c.nextRequestID(),
		Method:  "initialize",
		Params:  params,
	}

	resp, err := c.doRequest(ctx, req)
	if err != nil {
		return fmt.Errorf("initialize: %w", err)
	}
	if resp.Error != nil {
		return fmt.Errorf("initialize: %w", resp.Error)
	}

	return nil
}

// CallTool invokes a named MCP tool and returns the response.
// If the request fails with a session-related error, the cached session is
// cleared and the client re-initializes before retrying the call once.
func (c *Client) CallTool(ctx context.Context, name string, args map[string]any) (*JSONRPCResponse, error) {
	return c.withSessionRetry(ctx, func() (*JSONRPCResponse, error) {
		return c.doRequest(ctx, JSONRPCRequest{
			JSONRPC: "2.0",
			ID:      c.nextRequestID(),
			Method:  "tools/call",
			Params: ToolCallParams{
				Name:      name,
				Arguments: args,
			},
		})
	})
}

// maxToolListPages bounds tools/list pagination against a misbehaving server.
const maxToolListPages = 100

// ListTools queries the server for available tools, following nextCursor
// until the last page so the result holds the complete catalog. It
// re-initializes once if the cached session has expired.
func (c *Client) ListTools(ctx context.Context) (*JSONRPCResponse, error) {
	var all []ToolInfo
	seen := map[string]bool{}
	cursor := ""
	for page := 1; ; page++ {
		var params any
		if cursor != "" {
			params = map[string]any{"cursor": cursor}
		}
		resp, err := c.withSessionRetry(ctx, func() (*JSONRPCResponse, error) {
			return c.doRequest(ctx, JSONRPCRequest{
				JSONRPC: "2.0",
				ID:      c.nextRequestID(),
				Method:  "tools/list",
				Params:  params,
			})
		})
		if err != nil || resp.Error != nil || resp.Result == nil {
			return resp, err
		}
		all = append(all, resp.Result.Tools...)
		next := resp.Result.NextCursor
		if next == "" {
			resp.Result.Tools = all
			return resp, nil
		}
		if seen[next] || page >= maxToolListPages {
			return nil, fmt.Errorf("tools/list: pagination did not end after %d page(s)", page)
		}
		seen[next] = true
		cursor = next
	}
}

// withSessionRetry runs send and, if the server rejected the session, clears
// it, re-initializes, and sends once more. A session rejection means the
// request was not processed, so resending is safe.
func (c *Client) withSessionRetry(ctx context.Context, send func() (*JSONRPCResponse, error)) (*JSONRPCResponse, error) {
	resp, err := send()
	if !isSessionError(resp, err) {
		return resp, err
	}
	c.logf("--- MCP session invalid, re-initializing for %s", endpointForLog(c.endpoint))
	c.sessionID = ""
	ClearSession(c.endpoint)
	if initErr := c.doInitialize(ctx); initErr != nil {
		return nil, initErr
	}
	if c.sessionID != "" {
		SaveSession(c.endpoint, c.sessionID)
	}
	return send()
}

// ListToolsCached returns tools from the session cache if available and fresh.
// On a cache miss, it calls ListTools and caches the result for future use.
func (c *Client) ListToolsCached(ctx context.Context) ([]ToolInfo, error) {
	if tools := LoadTools(c.endpoint); len(tools) > 0 {
		c.logf("--- MCP reusing cached tools for %s", endpointForLog(c.endpoint))
		return tools, nil
	}

	resp, err := c.ListTools(ctx)
	if err != nil {
		return nil, err
	}
	if resp.Error != nil {
		return nil, resp.Error
	}
	if resp.Result == nil {
		return nil, fmt.Errorf("tools/list: empty result")
	}

	tools := resp.Result.Tools
	// Best-effort cache — don't fail if caching errors.
	SaveTools(c.endpoint, tools)

	return tools, nil
}

// isSessionError reports whether the server rejected a request because of its
// session or credentials, before processing it, so re-initializing and
// resending is safe even for tools/call. Only statuses that cannot follow
// execution qualify: 401/403 (credentials) and 400/404 whose body mentions the
// session (the MCP response to a missing or unknown Mcp-Session-Id), plus a
// JSON-RPC session error. Other failures that merely mention a session, such
// as a 503 from an upstream service, are not retried.
func isSessionError(resp *JSONRPCResponse, err error) bool {
	if err != nil {
		status, body, ok := httpErrorStatus(err)
		if !ok {
			return false
		}
		switch status {
		case http.StatusUnauthorized, http.StatusForbidden:
			return true
		case http.StatusBadRequest, http.StatusNotFound:
			return strings.Contains(strings.ToLower(body), "session")
		}
		return false
	}
	if resp != nil && resp.Error != nil {
		return strings.Contains(strings.ToLower(resp.Error.Message), "session")
	}
	return false
}

// httpErrorStatus parses the "HTTP <status>: <body>" errors doRequest returns.
func httpErrorStatus(err error) (int, string, bool) {
	msg := err.Error()
	rest, ok := strings.CutPrefix(msg, "HTTP ")
	if !ok {
		return 0, "", false
	}
	code, body, ok := strings.Cut(rest, ":")
	if !ok {
		return 0, "", false
	}
	status, convErr := strconv.Atoi(code)
	if convErr != nil {
		return 0, "", false
	}
	return status, body, true
}

// doRequest sends a JSON-RPC request and parses the SSE response.
func (c *Client) doRequest(ctx context.Context, rpcReq JSONRPCRequest) (*JSONRPCResponse, error) {
	body, err := json.Marshal(rpcReq)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	c.logf(">>> MCP %s %s (response-header-timeout=%s)\n%s", rpcReq.Method, endpointForLog(c.endpoint), c.responseHeaderTimeout, string(body))

	if err := config.ValidateEndpointURL(c.endpoint); err != nil {
		return nil, fmt.Errorf("invalid endpoint %q: %w", endpointForLog(c.endpoint), err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json, text/event-stream")
	httpReq.Header.Set("User-Agent", fmt.Sprintf("a365/%s (Go)", version.Version))

	if c.sessionID != "" {
		httpReq.Header.Set("Mcp-Session-Id", c.sessionID)
	}

	if c.tokenProvider == nil {
		return nil, fmt.Errorf("token provider not configured")
	}

	token, err := c.tokenProvider(ctx)
	if err != nil {
		return nil, fmt.Errorf("get token: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.doHTTPWithRetry(ctx, httpReq, body, rpcReq.Method != "tools/call")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	// Store session ID from response header
	if sid := resp.Header.Get("Mcp-Session-Id"); sid != "" {
		c.sessionID = sid
	}

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, &HTTPStatusError{StatusCode: resp.StatusCode, Body: string(bodyBytes)}
	}

	contentType := resp.Header.Get("Content-Type")

	var rpcResp *JSONRPCResponse
	if strings.HasPrefix(contentType, "text/event-stream") {
		requestID := rpcReq.ID
		rpcResp, err = parseSSE(resp.Body, &requestID)
	} else {
		// Plain JSON response
		rpcResp = &JSONRPCResponse{}
		err = json.NewDecoder(resp.Body).Decode(rpcResp)
	}

	if err != nil {
		return nil, err
	}

	if rpcResp != nil {
		respBytes, _ := json.MarshalIndent(rpcResp, "", "  ")
		c.logf("<<< MCP response\n%s", string(respBytes))
	}

	return rpcResp, nil
}

// isRetryableStatus returns true for HTTP status codes that warrant a retry.
// A non-idempotent request (tools/call, which may write) is retried only on
// 429, where the server rejected it before doing any work; a 502, 503, or 504
// from a gateway can arrive after the tool already ran.
func isRetryableStatus(code int, idempotent bool) bool {
	switch code {
	case http.StatusTooManyRequests: // 429
		return true
	case http.StatusBadGateway, // 502
		http.StatusServiceUnavailable, // 503
		http.StatusGatewayTimeout:     // 504
		return idempotent
	}
	return false
}

// HTTPStatusError reports a non-200 response from the MCP server.
type HTTPStatusError struct {
	StatusCode int
	Body       string
}

func (e *HTTPStatusError) Error() string {
	return fmt.Sprintf("HTTP %d: %s", e.StatusCode, e.Body)
}

// isRetryableNetworkError reports whether a transport error permits a retry.
// Idempotent requests retry on any transport error. A non-idempotent request
// retries only when the connection was never established, so the server
// cannot have received it.
func isRetryableNetworkError(err error, idempotent bool) bool {
	if idempotent {
		return true
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return true
	}
	var opErr *net.OpError
	return errors.As(err, &opErr) && opErr.Op == "dial"
}

// retryDelay computes the backoff duration for the given attempt, respecting
// the Retry-After header for 429 responses when present.
func retryDelay(attempt int, resp *http.Response, base time.Duration) time.Duration {
	if resp != nil && resp.StatusCode == http.StatusTooManyRequests {
		if ra := resp.Header.Get("Retry-After"); ra != "" {
			if secs, err := strconv.Atoi(ra); err == nil && secs > 0 {
				return time.Duration(secs) * time.Second
			}
		}
	}
	return base * (1 << attempt) // base, 2*base, ...
}

// doHTTPWithRetry executes the HTTP request, retrying on transient failures
// with exponential backoff. body is the raw request payload used to reset the
// request body on each retry. idempotent is false for requests that may have
// side effects, which are retried only when the server cannot have run them.
func (c *Client) doHTTPWithRetry(ctx context.Context, httpReq *http.Request, body []byte, idempotent bool) (*http.Response, error) {
	var resp *http.Response
	var err error

	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		// Reset the request body for each attempt (consumed by prior Do call).
		httpReq.Body = io.NopCloser(bytes.NewReader(body))
		httpReq.GetBody = func() (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(body)), nil
		}

		resp, err = c.httpClient.Do(httpReq)

		// On network error, decide whether to retry.
		if err != nil {
			if errors.Is(err, errAuthenticatedRedirect) {
				return nil, errAuthenticatedRedirect
			}
			if attempt < c.maxRetries && isRetryableNetworkError(err, idempotent) {
				delay := c.retryBaseDelay * (1 << attempt)
				c.logf("retrying request (attempt %d/%d) after %v...", attempt+1, c.maxRetries, delay)
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(delay):
				}
				continue
			}
			var urlErr *url.Error
			if errors.As(err, &urlErr) {
				err = urlErr.Err
			}
			return nil, fmt.Errorf("HTTP request: %w", err)
		}

		// Successful status or non-retryable error status — return immediately.
		if !isRetryableStatus(resp.StatusCode, idempotent) {
			return resp, nil
		}

		// Retryable status code — close the body and retry if we have attempts left.
		if attempt < c.maxRetries {
			delay := retryDelay(attempt, resp, c.retryBaseDelay)
			resp.Body.Close()
			c.logf("retrying request (attempt %d/%d) after %v...", attempt+1, c.maxRetries, delay)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(delay):
			}
			continue
		}

		// Out of retries — return the last (failed) response for the caller to handle.
		return resp, nil
	}

	// Should not be reached, but just in case.
	return resp, err
}

// parseSSE reads an SSE stream and extracts the JSON-RPC response for requestID.
func parseSSE(r io.Reader, requestID *int) (*JSONRPCResponse, error) {
	scanner := bufio.NewScanner(r)

	// Increase buffer size for large responses.
	buf := make([]byte, 0, 1024*1024)
	scanner.Buffer(buf, 10*1024*1024)

	var dataLines []string

	for scanner.Scan() {
		line := scanner.Text()

		if strings.HasPrefix(line, "data:") {
			// Handle both "data: payload" (with space) and "data:payload" (without)
			payload := strings.TrimPrefix(line, "data:")
			payload = strings.TrimPrefix(payload, " ")
			dataLines = append(dataLines, payload)
			continue
		}

		// Empty line = end of event
		if line == "" && len(dataLines) > 0 {
			data := strings.Join(dataLines, "\n")
			dataLines = nil

			var resp JSONRPCResponse
			if err := json.Unmarshal([]byte(data), &resp); err != nil {
				// Skip non-JSON events (e.g., keep-alive)
				continue
			}
			if resp.Result == nil && resp.Error == nil {
				continue
			}
			if requestID != nil && resp.ID != *requestID {
				continue
			}
			return &resp, nil
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read SSE: %w", err)
	}

	// If we collected data but didn't hit an empty line (stream ended)
	if len(dataLines) > 0 {
		data := strings.Join(dataLines, "\n")
		var resp JSONRPCResponse
		if err := json.Unmarshal([]byte(data), &resp); err != nil {
			return nil, fmt.Errorf("parse final SSE data: %w", err)
		}
		if resp.Result == nil && resp.Error == nil {
			return nil, fmt.Errorf("no MCP response in SSE stream")
		}
		if requestID != nil && resp.ID != *requestID {
			return nil, fmt.Errorf("no MCP response for request %d in SSE stream", *requestID)
		}
		return &resp, nil
	}

	return nil, fmt.Errorf("no MCP response in SSE stream")
}
