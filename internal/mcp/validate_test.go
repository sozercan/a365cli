package mcp

import (
	"maps"
	"strings"
	"testing"
)

type object = map[string]any

func TestValidateArgs(t *testing.T) {
	message := object{
		"type": "object",
		"properties": object{
			"chatId":   object{"type": "string"},
			"count":    object{"type": "integer"},
			"priority": object{"type": "string", "enum": []any{"low", "high"}},
			"members":  object{"type": "array", "items": object{"type": "string"}},
			"location": object{"type": "object", "required": []any{"displayName"}},
		},
		"required": []any{"chatId"},
	}
	with := func(extra object) object {
		schema := maps.Clone(message)
		maps.Copy(schema, extra)
		return schema
	}
	tools := []ToolInfo{
		{Name: "Message", InputSchema: message},
		{Name: "Anything"},
		{Name: "NoArguments", InputSchema: object{"type": "object"}},
		{Name: "Open", InputSchema: with(object{"additionalProperties": true})},
		{Name: "Closed", InputSchema: with(object{"additionalProperties": false})},
		{Name: "Composed", InputSchema: with(object{"allOf": []any{object{"type": "object"}}})},
		{Name: "Broken", InputSchema: object{"type": "invalid"}},
	}
	for _, tt := range []struct {
		tool string
		args object
		want string // in the only error, or empty if valid
	}{
		{"Message", object{"chatId": "c", "count": 5, "priority": "low", "members": []string{"a"}, "location": object{"displayName": "Room"}}, ""},
		{"Message", object{}, "chatId"},
		{"Message", object{"chatId": 123}, "/chatId"},
		{"Message", object{"chatId": "c", "count": "many"}, "/count"},
		{"Message", object{"chatId": "c", "priority": "critical"}, "/priority"},
		{"Message", object{"chatId": "c", "members": []int{1}}, "/members/0"},
		{"Message", object{"chatId": "c", "location": object{}}, "/location"},
		// Servers reject arguments a tool does not declare, though the
		// published schemas rarely say so.
		{"Message", object{"chatId": "c", "userId": "u"}, "/userId"},
		{"NoArguments", object{}, ""},
		{"NoArguments", object{"userId": "u"}, "/userId"},
		{"Open", object{"chatId": "c", "userId": "u"}, ""},
		{"Closed", object{"chatId": "c", "userId": "u"}, "userId"},
		{"Composed", object{"chatId": "c", "userId": "u"}, ""},
		{"Anything", object{"any": "args"}, ""},
		// A tool the server does not list cannot be called, so a dry run must
		// not report its arguments as valid.
		{"Unlisted", object{}, "Unlisted"},
	} {
		result, err := ValidateArgs(tools, tt.tool, tt.args)
		if err != nil {
			t.Errorf("%s %v: %v", tt.tool, tt.args, err)
			continue
		}
		if result.Valid != (tt.want == "") || result.Valid != (len(result.Errors) == 0) || !strings.Contains(strings.Join(result.Errors, "\n"), tt.want) {
			t.Errorf("%s %v: %+v, want an error with %q", tt.tool, tt.args, result, tt.want)
		}
	}
	if result, err := ValidateArgs(tools, "Broken", object{}); err == nil {
		t.Errorf("a schema that cannot be used: %+v", result)
	}
}

func BenchmarkValidateArgs(b *testing.B) {
	snap, err := LoadSnapshot("../../testdata/mcp-tools.json")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if result, err := ValidateArgs(snap["teams"].Tools, "DeleteChat", object{"chatId": "abc"}); err != nil || !result.Valid {
			b.Fatalf("unexpected validation result: %+v, %v", result, err)
		}
	}
}
