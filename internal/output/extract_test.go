package output

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/sozercan/a365cli/internal/mcp"
)

func TestExtractContent(t *testing.T) {
	texts := func(texts ...string) *mcp.Result {
		result := &mcp.Result{}
		for _, text := range texts {
			result.Content = append(result.Content, mcp.Content{Type: "text", Text: text})
		}
		return result
	}
	for name, tt := range map[string]struct {
		result *mcp.Result
		want   string // "" for an error
	}{
		"an object":                       {texts(`{"teams":[]}`), `{"teams":[]}`},
		"an array":                        {texts(`[{"id":"1"}]`), `{"items":[{"id":"1"}]}`},
		"the first JSON":                  {texts("Done.", `{"id":"1"}`, `{"id":"2"}`), `{"id":"1"}`},
		"an object after a status":        {texts("Retrieved.\n{\"value\":[]}"), `{"value":[]}`},
		"an array after a status":         {texts("Done.\n[{\"id\":\"1\"}]"), `{"items":[{"id":"1"}]}`},
		"array after a broken object":     {texts("Done.\n{bad\n[1]"), `{"items":[1]}`},
		"only the first object is tried":  {texts("Done.\n{bad\n{}"), `{"message":"Done.\n{bad\n{}"}`},
		"text":                            {texts("Message sent.", "Bye."), `{"message":"Message sent.\nBye."}`},
		"broken JSON":                     {texts("[\n{\"id\":\"1\"}"), `{"message":"[\n{\"id\":\"1\"}"}`},
		"a number out of range":           {texts(`{"id":"1","size":1e999}`), `{"message":"{\"id\":\"1\",\"size\":1e999}"}`},
		"an inner response":               {texts(`{"rawResponse":"{\"value\":[]}","message":"ok"}`), `{"value":[]}`},
		"an inner response of plain text": {texts(`{"rawResponse":"not json"}`), `{"rawResponse":"not json"}`},
		"an inner null":                   {texts(`{"rawResponse":"null"}`), `{"rawResponse":"null"}`},
		"an empty inner response":         {texts(`{"rawResponse":""}`), `{"rawResponse":""}`},
		"an inner object":                 {texts(`{"rawResponse":{"id":"1"}}`), `{"rawResponse":{"id":"1"}}`},
		// Work IQ returns results only as structured content.
		"structured":                   {&mcp.Result{StructuredContent: object{"id": "m1"}}, `{"id":"m1"}`},
		"structured, inner response":   {&mcp.Result{StructuredContent: object{"rawResponse": `{"id":"m1"}`}}, `{"id":"m1"}`},
		"structured, empty":            {&mcp.Result{StructuredContent: object{}}, `{}`},
		"structured, empty, with text": {&mcp.Result{StructuredContent: object{}, Content: texts(`{"id":"t1"}`).Content}, `{"id":"t1"}`},
		"nothing":                      {&mcp.Result{}, ""},
		"only an image":                {&mcp.Result{Content: []mcp.Content{{Type: "image"}}}, ""},
	} {
		data, err := ExtractContent(tt.result)
		got, _ := json.Marshal(data)
		if tt.want == "" && err == nil || tt.want != "" && (err != nil || string(got) != tt.want) {
			t.Errorf("%s: %s, %v; want %s", name, got, err, tt.want)
		}
	}
}

func BenchmarkExtractContent(b *testing.B) {
	b.Run("Structured", func(b *testing.B) {
		result := &mcp.Result{StructuredContent: object{"id": "1"}}
		b.ReportAllocs()
		for b.Loop() {
			ExtractContent(result)
		}
	})
	for _, n := range []int{20, 5000} {
		b.Run("Status/"+strconv.Itoa(n), func(b *testing.B) {
			row := `{"id":"1","bodyPreview":"` + strings.Repeat("x", 620) + `"}`
			text := "Done.\n" + `{"value":[` + strings.Repeat(row+",", n-1) + row + `]}`
			result := &mcp.Result{Content: []mcp.Content{{Type: "text", Text: text}}}
			data, err := ExtractContent(result)
			if err != nil || len(ToRows(data, "value")) != n {
				b.Fatal("invalid status response", err)
			}
			b.ReportAllocs()
			for b.Loop() {
				ExtractContent(result)
			}
		})
	}
}

func TestPageOf(t *testing.T) {
	entries := []any{object{"name": "one"}, object{"name": "two"}}
	for name, data := range map[string]object{
		"named list":  {"chats": entries, "value": []any{}},
		"Graph value": {"value": entries},
		"bare array":  {"items": entries},
	} {
		if page := PageOf(data, "chats"); len(page.Rows) != 2 || page.More() {
			t.Errorf("%s: rows = %v, more = %v; want both entries and no more", name, page.Rows, page.More())
		}
	}
	// An empty list and no list at all are different answers.
	if page := PageOf(object{"value": []any{}}, "chats"); page.Rows == nil || len(page.Rows) != 0 {
		t.Errorf("empty list: rows = %#v, want an empty list", page.Rows)
	}
	if page := PageOf(object{"message": "ok"}, "chats"); page.Rows != nil {
		t.Errorf("no list: rows = %#v, want nil", page.Rows)
	}
}

// A cursor continues after the whole page, so once rows are cut from the page
// it would skip them.
func TestPageLimitDropsCursorWithRows(t *testing.T) {
	page := PageOf(object{"value": []any{object{}, object{}}, "@odata.nextLink": "next"}, "messages")
	if whole := page.Limit(2); whole.Next != "next" || !whole.More() {
		t.Errorf("Limit(2) = %+v, want the cursor of a page it did not cut", whole)
	}
	if cut := page.Limit(1); len(cut.Rows) != 1 || cut.Next != "" || !cut.More() {
		t.Errorf("Limit(1) = %+v, want one row, no cursor, and more to come", cut)
	}
}
