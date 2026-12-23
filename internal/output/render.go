package output

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"text/tabwriter"
)

// renderTable writes rows as an aligned table with headers.
//
// A column's width, if it has one, is both the least space it takes and where
// its values are cut. Other columns are sized to their content.
func renderTable(w io.Writer, columns []Column, rows []map[string]any) {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	defer tw.Flush()
	line := func(cell func(Column) string) {
		cells := make([]string, len(columns))
		for i, col := range columns {
			cells[i] = cell(col)
			if i < len(columns)-1 { // the last column needs no padding
				cells[i] += strings.Repeat(" ", max(0, col.Width-len(cells[i])))
			}
		}
		fmt.Fprintln(tw, strings.Join(cells, "\t"))
	}
	line(func(col Column) string { return col.Header })
	for _, row := range rows {
		line(func(col Column) string { return truncate(col.Extract(row), col.Width) })
	}
}

// renderTSV writes rows as tab-separated values with a header row.
func renderTSV(w io.Writer, columns []Column, rows []map[string]any) {
	line := func(cell func(Column) string) {
		cells := make([]string, len(columns))
		for i, col := range columns {
			cells[i] = cell(col)
		}
		fmt.Fprintln(w, strings.Join(cells, "\t"))
	}
	line(func(col Column) string { return col.Header })
	for _, row := range rows {
		line(func(col Column) string { return col.Extract(row) })
	}
}

// RenderKeyValue writes an item as sorted key: value pairs.
func RenderKeyValue(w io.Writer, item map[string]any) {
	keys := slices.Sorted(maps.Keys(item))
	width := 0
	for _, k := range keys {
		width = max(width, len(k))
	}
	for _, k := range keys {
		fmt.Fprintf(w, "%-*s  %s\n", width, k+":", formatValue(item[k]))
	}
}

// formatValue shows a value on one line, flattening what it holds.
func formatValue(v any) string {
	var parts []string
	switch v := v.(type) {
	case nil:
	case map[string]any:
		for k, item := range v {
			parts = append(parts, fmt.Sprintf("%s=%v", k, item))
		}
		slices.Sort(parts)
	case []any:
		for _, item := range v {
			parts = append(parts, fmt.Sprint(item))
		}
	default:
		return fmt.Sprint(v)
	}
	return strings.Join(parts, ", ")
}
