package output

import (
	"bytes"
	"strings"
	"testing"

	"github.com/sozercan/a365cli/internal/mcp"
)

func TestParseFormat(t *testing.T) {
	for name, want := range map[string]Format{"": FormatHuman, "table": FormatHuman, "json": FormatJSON, "tsv": FormatPlain, "plain": FormatPlain} {
		if got := ParseFormat(name); got != want {
			t.Errorf("ParseFormat(%q) = %d, want %d", name, got, want)
		}
	}
}

var people = Table{"people", []Column{{Header: "NAME", Width: 10, Extract: text("name")}, {Header: "ID", Extract: text("id")}}}

// Each method, in each format.
func TestFormatter(t *testing.T) {
	rows := []object{{"name": "Alice", "id": "1"}, {"name": "A very long name", "id": "12345678"}}
	item := object{"name": "Test", "count": 42.0, "detail": nil, "tags": []any{"a", "b"}, "from": object{"id": "1", "displayName": "Alice"}}
	for _, tt := range []struct {
		name             string
		print            func(*Formatter) error
		human, plain, js string
	}{
		{
			"a list", func(f *Formatter) error { return f.PrintList(people, rows) },
			"NAME        ID\nAlice       1\nA very ...  12345678\n",
			"NAME\tID\nAlice\t1\nA very long name\t12345678\n",
			`{"people":[{"id":"1","name":"Alice"},{"id":"12345678","name":"A very long name"}]}`,
		},
		{
			"an empty list", func(f *Formatter) error { return f.PrintList(people, nil) },
			"NAME        ID\n", "NAME\tID\n", `{"people":[]}`,
		},
		{
			"a page", func(f *Formatter) error { return f.PrintPage(people, Page{Rows: rows[:1], Next: "next"}) },
			"NAME        ID\nAlice       1\nShowing 1 people; there are more.\n",
			"NAME\tID\nAlice\t1\nShowing 1 people; there are more.\n",
			`{"more":true,"nextLink":"next","people":[{"id":"1","name":"Alice"}]}`,
		},
		{
			"a cut page", func(f *Formatter) error { return f.PrintPage(people, Page{Rows: rows}.Limit(1)) },
			"NAME        ID\nAlice       1\nShowing 1 people; there are more.\n",
			"NAME\tID\nAlice\t1\nShowing 1 people; there are more.\n",
			`{"more":true,"people":[{"id":"1","name":"Alice"}]}`,
		},
		{
			"not a list", func(f *Formatter) error { return f.PrintPage(people, NotAList(object{"message": "ok"})) },
			"message:  ok\n", "message:  ok\n", `{"message":"ok"}`,
		},
		{
			"an item", func(f *Formatter) error { return f.PrintItem(item) },
			"count:  42\ndetail:  \nfrom:   displayName=Alice, id=1\nname:   Test\ntags:   a, b\n",
			"count:  42\ndetail:  \nfrom:   displayName=Alice, id=1\nname:   Test\ntags:   a, b\n",
			`{"count":42,"detail":null,"from":{"displayName":"Alice","id":"1"},"name":"Test","tags":["a","b"]}`,
		},
		{
			"a message", func(f *Formatter) error { return f.PrintMessage("Sent", object{"id": "<1>"}) },
			"Sent\n", "Sent\n", `{"id":"<1>"}`,
		},
	} {
		for format, want := range map[Format]string{FormatHuman: tt.human, FormatPlain: tt.plain, FormatJSON: tt.js} {
			var out bytes.Buffer
			if err := tt.print(&Formatter{Format: format, Writer: &out, Notes: &out}); err != nil {
				t.Errorf("%s: %v", tt.name, err)
			}
			got := out.String()
			if format == FormatJSON {
				got = strings.NewReplacer("\n", "", "  ", "", ": ", ":").Replace(got)
			}
			if got != want {
				t.Errorf("%s, format %d:\n%s\nwant\n%s", tt.name, format, got, want)
			}
		}
	}
}

func TestPrintDryRun(t *testing.T) {
	for _, tt := range []struct {
		validation *mcp.ValidationResult
		human, js  string
		wantErr    bool
	}{
		{&mcp.ValidationResult{Valid: true}, "✓ Arguments valid", `"valid": true`, false},
		{&mcp.ValidationResult{Errors: []string{"/chatId: missing"}}, "✗ Validation errors:\n  - /chatId: missing", `"/chatId: missing"`, true},
		{nil, "⚠ Validation skipped", `"validation": null`, false},
	} {
		for format, want := range map[Format][]string{
			FormatHuman: {"Dry run: would send message\n\n", tt.human},
			FormatJSON:  {`"dry_run": true`, `"action": "chats.send"`, tt.js},
		} {
			var out bytes.Buffer
			err := (&Formatter{Format: format, Writer: &out}).PrintDryRun("send message", object{"action": "chats.send"}, tt.validation)
			if (err != nil) != tt.wantErr {
				t.Errorf("%+v: err = %v", tt.validation, err)
			}
			for _, want := range want {
				if !strings.Contains(out.String(), want) {
					t.Errorf("output lacks %q:\n%s", want, out.String())
				}
			}
		}
	}
}
