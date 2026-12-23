package output

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sozercan/a365cli/internal/mcp"
)

// ExtractContent unwraps the MCP JSON-RPC response to get the domain data.
// It parses Content[].Text JSON strings into a map[string]any.
func ExtractContent(resp *mcp.JSONRPCResponse) (map[string]any, error) {
	if resp == nil {
		return nil, fmt.Errorf("nil response")
	}
	if resp.Error != nil {
		return nil, fmt.Errorf("MCP error %d: %s", resp.Error.Code, resp.Error.Message)
	}
	if resp.Result == nil {
		return nil, fmt.Errorf("empty response")
	}
	// Structured content is the authoritative tool result when present. An
	// explicitly empty object is a valid (empty) result unless the server also
	// sent text content to fall back on.
	if sc := resp.Result.StructuredContent; sc != nil {
		if len(sc) > 0 {
			return unwrapRawResponse(sc), nil
		}
		if len(resp.Result.Content) == 0 {
			return map[string]any{}, nil
		}
	}
	if len(resp.Result.Content) == 0 {
		return nil, fmt.Errorf("empty response")
	}

	// Find the first text content block that contains JSON
	for _, c := range resp.Result.Content {
		if c.Type != "text" {
			continue
		}
		text := strings.TrimSpace(c.Text)
		if text == "" {
			continue
		}

		// Try to parse as JSON object
		if strings.HasPrefix(text, "{") {
			var data map[string]any
			if err := json.Unmarshal([]byte(text), &data); err != nil {
				continue
			}
			return unwrapRawResponse(data), nil
		}

		// Try to parse as JSON array — wrap in a generic key
		if strings.HasPrefix(text, "[") {
			var arr []any
			if err := json.Unmarshal([]byte(text), &arr); err != nil {
				continue
			}
			return map[string]any{"items": arr}, nil
		}

		// Some servers embed JSON after a status message, e.g.
		// "Events retrieved successfully.\n{\"value\":[...]}"
		if idx := strings.Index(text, "\n{"); idx >= 0 {
			jsonPart := strings.TrimSpace(text[idx+1:])
			var data map[string]any
			if err := json.Unmarshal([]byte(jsonPart), &data); err == nil {
				return unwrapRawResponse(data), nil
			}
		}
		if idx := strings.Index(text, "\n["); idx >= 0 {
			jsonPart := strings.TrimSpace(text[idx+1:])
			var arr []any
			if err := json.Unmarshal([]byte(jsonPart), &arr); err == nil {
				return map[string]any{"items": arr}, nil
			}
		}
	}

	// If no JSON found, return the raw text
	var texts []string
	for _, c := range resp.Result.Content {
		if c.Type == "text" && strings.TrimSpace(c.Text) != "" {
			texts = append(texts, c.Text)
		}
	}
	if len(texts) > 0 {
		return map[string]any{"message": strings.Join(texts, "\n")}, nil
	}

	return nil, fmt.Errorf("no content in response")
}

// unwrapRawResponse handles servers that return {"rawResponse": "<json-string>", "message": "..."}
// by parsing the rawResponse string and merging or replacing the outer data.
func unwrapRawResponse(data map[string]any) map[string]any {
	raw, ok := data["rawResponse"]
	if !ok {
		return data
	}
	rawStr, ok := raw.(string)
	if !ok {
		return data
	}
	var inner map[string]any
	if err := json.Unmarshal([]byte(rawStr), &inner); err != nil {
		return data
	}
	// Return the inner parsed JSON (the actual Graph response)
	return inner
}

// ToRows extracts a named array from domain data as a slice of maps.
// e.g., ToRows(data, "teams") extracts data["teams"] as []map[string]any.
func ToRows(data map[string]any, key string) []map[string]any {
	arr, ok := data[key]
	if !ok {
		return nil
	}

	slice, ok := arr.([]any)
	if !ok {
		return nil
	}

	rows := make([]map[string]any, 0, len(slice))
	for _, item := range slice {
		if m, ok := item.(map[string]any); ok {
			rows = append(rows, m)
		}
	}
	return rows
}

// Page is one list response: some rows, and whether there are more.
type Page struct {
	// Rows are the entries. It is nil when the response holds no list, and
	// empty when it holds an empty one.
	Rows []map[string]any
	// Next is the cursor for the rows after these, empty if there are none or
	// the server gave no cursor.
	Next string
	// Truncated reports that the list goes on although there is no cursor.
	Truncated bool

	data map[string]any // the whole response
}

// More reports whether the list goes on after Rows.
func (p Page) More() bool { return p.Truncated || p.Next != "" }

// Limit keeps the first max rows (0 keeps all). The cursor is dropped with the
// rows before it: continuing from it would skip them.
func (p Page) Limit(max int) Page {
	if max > 0 && len(p.Rows) > max {
		p.Rows, p.Next, p.Truncated = p.Rows[:max], "", true
	}
	return p
}

// PageOf finds the named list in a response. Servers either name the list or
// use Microsoft Graph's "value"; ExtractContent calls a bare array "items".
func PageOf(data map[string]any, entity string) Page {
	page := Page{data: data}
	for _, key := range []string{entity, "value", "items"} {
		if page.Rows = ToRows(data, key); page.Rows != nil {
			break
		}
	}
	for _, key := range []string{"nextLink", "@odata.nextLink"} {
		if next, ok := data[key].(string); ok && next != "" {
			page.Next = next
			break
		}
	}
	return page
}
