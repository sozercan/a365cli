package output

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/sozercan/a365cli/internal/mcp"
)

// ExtractContent unwraps a tool's result to get the domain data.
func ExtractContent(result *mcp.Result) (map[string]any, error) {
	if len(result.StructuredContent) > 0 { // authoritative when present
		return unwrapRawResponse(result.StructuredContent), nil
	}
	texts := result.Texts()
	for _, text := range texts {
		if data := parseText(strings.TrimSpace(text)); data != nil {
			return data, nil
		}
	}
	switch {
	case len(texts) > 0:
		return map[string]any{"message": strings.Join(texts, "\n")}, nil
	case result.StructuredContent != nil && len(result.Content) == 0:
		return map[string]any{}, nil
	default:
		return nil, errors.New("empty response")
	}
}

// parseText returns the JSON in a text block, or nil. Some servers put it after
// a status message, e.g. "Events retrieved successfully.\n{\"value\":[...]}".
func parseText(text string) map[string]any {
	if strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[") {
		return parseJSON(text)
	}
	for _, marker := range []string{"\n{", "\n["} {
		i := strings.Index(text, marker)
		if i < 0 {
			continue
		}
		if data := parseJSON(text[i+1:]); data != nil {
			return data
		}
	}
	return nil
}

// parseJSON returns a JSON object, or an array as the "items" of one. It returns
// nil for JSON that cannot be read exactly, such as a number out of range.
func parseJSON(text string) map[string]any {
	var value any
	if json.Unmarshal([]byte(text), &value) != nil {
		return nil
	}
	switch value := value.(type) {
	case map[string]any:
		return unwrapRawResponse(value)
	case []any:
		return map[string]any{"items": value}
	default:
		return nil
	}
}

// unwrapRawResponse returns the Graph response inside
// {"rawResponse": "<json-string>", "message": "..."}, as some servers send it.
func unwrapRawResponse(data map[string]any) map[string]any {
	raw, _ := data["rawResponse"].(string)
	if raw == "" {
		return data
	}
	var inner map[string]any
	if json.Unmarshal([]byte(raw), &inner) != nil || inner == nil {
		return data
	}
	return inner
}

// ToRows returns the objects in the named list, or nil if there is no such list.
func ToRows(data map[string]any, key string) []map[string]any {
	list, ok := data[key].([]any)
	if !ok {
		return nil
	}
	rows := make([]map[string]any, 0, len(list))
	for _, item := range list {
		if row, ok := item.(map[string]any); ok {
			rows = append(rows, row)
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

// NotAList is the page for a response that holds no list.
func NotAList(data map[string]any) Page { return Page{data: data} }

// PageOf finds the named list in a response. Servers either name the list or
// use Microsoft Graph's "value"; ExtractContent calls a bare array "items".
func PageOf(data map[string]any, entity string) Page {
	page := Page{data: data, Next: text("nextLink", "@odata.nextLink")(data)}
	for _, key := range []string{entity, "value", "items"} {
		if page.Rows = ToRows(data, key); page.Rows != nil {
			break
		}
	}
	return page
}
