// Package output renders results as tables, JSON, or tab-separated values.
package output

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"

	"github.com/sozercan/a365cli/internal/mcp"
)

// Format represents the output format.
type Format int

const (
	// FormatHuman is the default human-friendly table output.
	FormatHuman Format = iota
	// FormatJSON outputs clean JSON envelopes.
	FormatJSON
	// FormatPlain outputs tab-separated values for scripting.
	FormatPlain
)

// ParseFormat returns the format of that name, or the default one.
func ParseFormat(name string) Format {
	switch name {
	case "json":
		return FormatJSON
	case "tsv", "plain":
		return FormatPlain
	default:
		return FormatHuman
	}
}

// Formatter handles output rendering in one of three modes.
type Formatter struct {
	Format Format
	Writer io.Writer
	Notes  io.Writer // messages about the output; os.Stderr when nil
}

// PrintList prints a complete list.
func (f *Formatter) PrintList(table Table, rows []map[string]any) error {
	return f.PrintPage(table, Page{Rows: append([]map[string]any{}, rows...)})
}

// PrintPage prints a list response. If the list goes on, JSON says so in "more"
// and includes the cursor for the next page if there is one; the other formats
// mention it on stderr. A response with no recognizable list is printed whole,
// so that nothing is lost.
func (f *Formatter) PrintPage(table Table, page Page) error {
	if page.Rows != nil && f.Format != FormatJSON {
		table.Columns = table.pageColumns()
	}
	switch {
	case page.Rows == nil:
		return f.PrintItem(page.data)
	case f.Format == FormatJSON:
		out := map[string]any{table.Entity: page.Rows}
		if page.More() {
			out["more"] = true
		}
		if page.Next != "" {
			out["nextLink"] = page.Next
		}
		return f.writeJSON(out)
	case f.Format == FormatPlain:
		renderTSV(f.Writer, table.Columns, page.Rows)
	default:
		renderTable(f.Writer, table.Columns, page.Rows)
	}
	if page.More() {
		fmt.Fprintf(cmp.Or[io.Writer](f.Notes, os.Stderr), "Showing %d %s; there are more.\n", len(page.Rows), table.Entity)
	}
	return nil
}

// PrintItem prints a single item.
func (f *Formatter) PrintItem(item map[string]any) error {
	if f.Format == FormatJSON {
		return f.writeJSON(item)
	}
	RenderKeyValue(f.Writer, item)
	return nil
}

// PrintMessage prints text for people, or the data behind it as JSON.
func (f *Formatter) PrintMessage(text string, data map[string]any) error {
	if f.Format == FormatJSON {
		return f.writeJSON(data)
	}
	_, err := fmt.Fprintln(f.Writer, text)
	return err
}

// PrintDryRun prints what would happen, and whether the server would accept it:
// v is nil if that could not be checked. It fails if the server would not.
func (f *Formatter) PrintDryRun(action string, preview map[string]any, v *mcp.ValidationResult) error {
	if f.Format == FormatJSON {
		out := map[string]any{"dry_run": true, "validation": v}
		maps.Copy(out, preview)
		if err := f.writeJSON(out); err != nil {
			return err
		}
	} else {
		fmt.Fprintf(f.Writer, "Dry run: would %s\n\n", action)
		switch {
		case v == nil:
			fmt.Fprintln(f.Writer, "⚠ Validation skipped (could not reach server)")
		case v.Valid:
			fmt.Fprintln(f.Writer, "✓ Arguments valid against server schema")
		default:
			fmt.Fprintln(f.Writer, "✗ Validation errors:")
			for _, e := range v.Errors {
				fmt.Fprintf(f.Writer, "  - %s\n", e)
			}
		}
	}
	if v != nil && !v.Valid {
		return fmt.Errorf("validation failed: %d error(s)", len(v.Errors))
	}
	return nil
}

func (f *Formatter) writeJSON(v any) error {
	enc := json.NewEncoder(f.Writer)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// PrintError prints an error message to stderr.
func PrintError(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "Error: "+format+"\n", args...)
}
