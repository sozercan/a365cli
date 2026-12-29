package output

import (
	"bufio"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"text/tabwriter"
)

// writeRows writes a header and rows as TSV or an aligned table.
func (f *Formatter) writeRows(columns []Column, rows []map[string]any) error {
	// Own the buffer even when the caller supplied a *bufio.Writer.
	var buf bufio.Writer
	buf.Reset(f.Writer)
	var w io.Writer = &buf
	var tw *tabwriter.Writer
	if f.Format != FormatPlain {
		tw = tabwriter.NewWriter(&buf, 0, 4, 2, ' ', 0)
		w = tw
	}

	var line []byte
	writeLine := func(cell func(Column) string) error {
		line = line[:0]
		for i, col := range columns {
			s := cell(col)
			line = append(line, s...)
			if i < len(columns)-1 { // the last column needs no padding
				if tw != nil {
					line = append(line, strings.Repeat(" ", max(0, col.Width-len(s)))...)
				}
				line = append(line, '\t')
			}
		}
		line = append(line, '\n')
		_, err := w.Write(line)
		return err
	}
	if err := writeLine(func(col Column) string { return col.Header }); err != nil {
		return err
	}
	for _, row := range rows {
		err := writeLine(func(col Column) string {
			s := col.Extract(row)
			if tw != nil {
				return truncate(s, col.Width)
			}
			return s
		})
		if err != nil {
			return err
		}
	}
	if tw != nil {
		if err := tw.Flush(); err != nil {
			return err
		}
	}
	return buf.Flush()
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
