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

// PrintListFromData extracts the first list found under keys, applies an optional
// max limit, and prints it with the given entity name and column definitions.
// If none of the keys contain a list, it falls back to printing the full item so
// callers keep useful output when a server returns an unexpected shape.
func (f *Formatter) PrintListFromData(entity string, columns []Column, data map[string]any, max int, keys ...string) error {
	rows := RowsFromData(data, max, appendDefaultKey(entity, keys)...)
	if rows == nil {
		return f.PrintItem(data)
	}
	return f.PrintList(entity, columns, rows)
}

// RowsFromData extracts the first list found under keys and applies an optional
// max limit. A missing or non-list key returns nil; a present empty list returns
// an empty slice.
func RowsFromData(data map[string]any, max int, keys ...string) []map[string]any {
	for _, key := range keys {
		rows := ToRows(data, key)
		if rows == nil {
			continue
		}
		if max > 0 && len(rows) > max {
			return rows[:max]
		}
		return rows
	}
	return nil
}

func appendDefaultKey(entity string, keys []string) []string {
	if len(keys) > 0 {
		return keys
	}
	return []string{entity}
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
