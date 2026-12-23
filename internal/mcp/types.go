package mcp

import "strings"

// jsonRPCRequest is a JSON-RPC 2.0 request.
type jsonRPCRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

// jsonRPCResponse is a JSON-RPC 2.0 response: a result or an error. It does not
// leave this package, whose callers get one or the other.
type jsonRPCResponse struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      int       `json:"id"`
	Result  *Result   `json:"result,omitempty"`
	Error   *RPCError `json:"error,omitempty"`
}

// RPCError is a JSON-RPC error object.
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func (e *RPCError) Error() string { return e.Message }

// Result is the MCP result envelope.
type Result struct {
	Content []Content `json:"content,omitempty"`
	// IsError is set by tools/call responses when the tool itself failed.
	IsError bool `json:"isError,omitempty"`
	// StructuredContent is the tools/call result as a JSON object. Servers
	// such as Work IQ put results only here, leaving Content empty.
	StructuredContent map[string]any `json:"structuredContent,omitempty"`
	// Tools and NextCursor are set by tools/list responses, the latter when
	// more tools follow.
	Tools      []ToolInfo `json:"tools,omitempty"`
	NextCursor string     `json:"nextCursor,omitempty"`
}

// Texts returns the result's text blocks that are not blank.
func (r *Result) Texts() []string {
	var texts []string
	for _, c := range r.Content {
		if c.Type == "text" && strings.TrimSpace(c.Text) != "" {
			texts = append(texts, c.Text)
		}
	}
	return texts
}

// Content is a single content block in an MCP result.
type Content struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

// ToolInfo describes an available MCP tool.
type ToolInfo struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	InputSchema any    `json:"inputSchema,omitempty"`
}
