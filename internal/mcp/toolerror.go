package mcp

import (
	"cmp"
	"strings"
)

// ToolError reports a tools/call that reached the server but failed while
// executing the tool. The server signals it either with MCP's isError flag or
// with an "Error executing tool: ..." text payload instead of a JSON-RPC error.
type ToolError struct {
	Message string
}

func (e *ToolError) Error() string { return e.Message }

// toolCallError returns a *ToolError when the result is of a failed tool call.
func toolCallError(tool string, result *Result) error {
	text := strings.Join(result.Texts(), "\n")
	if result.IsError {
		return &ToolError{Message: cmp.Or(sanitizeToolError(text), "tool "+tool+" reported an error")}
	}
	return ToolErrorIn(text)
}

// ToolErrorIn returns a *ToolError if text is how agent365 MCP servers report a
// failed tool execution, e.g.
// "Error: Error executing tool: Unknown argument: 'x' for tool 'Y'.".
func ToolErrorIn(text string) error {
	const marker = "error executing tool"
	// Most text is not an error, and can be long, so look before cleaning it.
	start := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text), "Error:"))
	if len(start) < len(marker) || !strings.EqualFold(start[:len(marker)], marker) {
		return nil
	}
	return &ToolError{Message: sanitizeToolError(text)}
}

// sanitizeToolError normalizes a tool error payload: it strips the redundant
// leading "Error:" prefix, normalizes line endings, and drops blank and
// duplicate lines (servers often repeat the CorrelationId line).
func sanitizeToolError(message string) string {
	message = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(strings.TrimSpace(message))
	var lines []string
	seen := map[string]bool{"": true}
	for line := range strings.Lines(strings.TrimPrefix(message, "Error:")) {
		if line = strings.TrimSpace(line); !seen[line] {
			seen[line] = true
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}
