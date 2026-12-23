package output

import (
	"encoding/json"
	"fmt"
	"io"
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

// Formatter handles output rendering in one of three modes.
type Formatter struct {
	Format Format
	Writer io.Writer // defaults to os.Stdout
	Notes  io.Writer // messages about the output; os.Stderr when nil
}

// NewFormatter creates a new output formatter from a format string.
// "json" → FormatJSON, "tsv" or "plain" → FormatPlain, anything else → FormatHuman.
func NewFormatter(format string) *Formatter {
	f := FormatHuman
	switch format {
	case "json":
		f = FormatJSON
	case "tsv", "plain":
		f = FormatPlain
	}
	return &Formatter{Format: f, Writer: os.Stdout}
}

// PrintList outputs a list of items with the given entity name and column definitions.
func (f *Formatter) PrintList(entity string, columns []Column, rows []map[string]any) error {
	switch f.Format {
	case FormatJSON:
		return f.writeJSON(map[string]any{entity: rows})
	case FormatPlain:
		RenderTSV(f.Writer, columns, rows)
		return nil
	default:
		RenderTable(f.Writer, columns, rows)
		return nil
	}
}

// PrintListFromData prints the named list in data, up to max entries (0 for
// all).
func (f *Formatter) PrintListFromData(entity string, columns []Column, data map[string]any, max int) error {
	return f.PrintPage(entity, columns, PageOf(data, entity).Limit(max))
}

// PrintPage prints a list response. If the list goes on, JSON says so in "more"
// and includes the cursor for the next page if there is one; the other formats
// mention it on stderr. A response with no
// recognizable list is printed whole, so that nothing is lost.
func (f *Formatter) PrintPage(entity string, columns []Column, page Page) error {
	if page.Rows == nil {
		return f.PrintItem(page.data)
	}
	if f.Format == FormatJSON {
		out := map[string]any{entity: page.Rows}
		if page.More() {
			out["more"] = true
		}
		if page.Next != "" {
			out["nextLink"] = page.Next
		}
		return f.writeJSON(out)
	}
	if err := f.PrintList(entity, columns, page.Rows); err != nil {
		return err
	}
	if page.More() {
		notes := f.Notes
		if notes == nil {
			notes = os.Stderr
		}
		fmt.Fprintf(notes, "Showing %d %s; there are more.\n", len(page.Rows), entity)
	}
	return nil
}

// PrintItem outputs a single item.
func (f *Formatter) PrintItem(item map[string]any) error {
	switch f.Format {
	case FormatJSON:
		return f.writeJSON(item)
	default:
		RenderKeyValue(f.Writer, item)
		return nil
	}
}

// PrintMutation outputs the result of a write operation.
func (f *Formatter) PrintMutation(msg string, data map[string]any) error {
	switch f.Format {
	case FormatJSON:
		return f.writeJSON(data)
	default:
		fmt.Fprintln(f.Writer, msg)
		return nil
	}
}

// PrintMutationResult outputs a write's confirmation followed by the server's
// result fields. Use it when the response holds something the user needs next,
// such as an async operation token or a session ID, which PrintMutation would
// hide in table and TSV output.
func (f *Formatter) PrintMutationResult(msg string, data map[string]any) error {
	switch f.Format {
	case FormatJSON:
		return f.writeJSON(data)
	default:
		fmt.Fprintln(f.Writer, msg)
		RenderKeyValue(f.Writer, data)
		return nil
	}
}

// PrintDryRun outputs what WOULD happen without executing.
func (f *Formatter) PrintDryRun(action string, data map[string]any) error {
	switch f.Format {
	case FormatJSON:
		data["dry_run"] = true
		return f.writeJSON(data)
	default:
		fmt.Fprintf(f.Writer, "Dry run: would %s\n", action)
		return nil
	}
}

// PrintDryRunValidated outputs what WOULD happen, with optional schema validation results.
// If validation is nil, a "validation skipped" warning is shown.
// Returns an error when validation fails (for non-zero exit code).
func (f *Formatter) PrintDryRunValidated(action string, data map[string]any, v *mcp.ValidationResult) error {
	switch f.Format {
	case FormatJSON:
		data["dry_run"] = true
		if v != nil {
			data["validation"] = v
		} else {
			data["validation"] = nil
		}
		if err := f.writeJSON(data); err != nil {
			return err
		}
		if v != nil && !v.Valid {
			return fmt.Errorf("validation failed: %d error(s)", len(v.Errors))
		}
		return nil
	default:
		fmt.Fprintf(f.Writer, "Dry run: would %s\n", action)
		if v == nil {
			fmt.Fprintln(f.Writer, "\n⚠ Validation skipped (could not reach server)")
			return nil
		}
		if v.Valid {
			fmt.Fprintln(f.Writer, "\n✓ Arguments valid against server schema")
			return nil
		}
		fmt.Fprintln(f.Writer, "\n✗ Validation errors:")
		for _, e := range v.Errors {
			fmt.Fprintf(f.Writer, "  - %s\n", e)
		}
		return fmt.Errorf("validation failed: %d error(s)", len(v.Errors))
	}
}

// PrintRaw outputs a raw MCP response (fallback for unstructured content).
// Used when we can't parse the response into typed data.
func (f *Formatter) PrintRaw(resp *mcp.JSONRPCResponse) error {
	if resp.Error != nil {
		return fmt.Errorf("MCP error %d: %s", resp.Error.Code, resp.Error.Message)
	}

	if resp.Result == nil {
		fmt.Fprintln(f.Writer, "(no result)")
		return nil
	}

	// Try to extract and print clean content
	data, err := ExtractContent(resp)
	if err != nil {
		return err
	}

	return f.PrintItem(data)
}

// writeJSON writes pretty-printed JSON to the writer.
func (f *Formatter) writeJSON(v any) error {
	enc := json.NewEncoder(f.Writer)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// PrintError outputs an error message to stderr.
func PrintError(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "Error: "+format+"\n", args...)
}
