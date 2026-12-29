package output

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
)

func TestPrintPageRowBytes(t *testing.T) {
	table := Table{Columns: []Column{{Header: "N", Width: 4, Extract: text("name")}, {Header: "ID", Extract: text("id")}}}
	page := Page{Rows: []object{
		{"name": "李", "id": 7}, nil, {"name": "a\tb", "id": "a\nb"},
		{"name": "f\f", "id": "\v"}, {"name": "abc\xff", "id": "\xff"},
	}}
	for format, want := range map[Format]string{
		FormatHuman: "N     ID\n李     7\n      \na     b   a\nb\nf\n      \nabc\xff\t\xff\n",
		FormatPlain: "N\tID\n李\t7\n\t\na\tb\ta\nb\nf\f\t\v\nabc\xff\t\xff\n",
	} {
		var out bytes.Buffer
		f := Formatter{Format: format, Writer: &out}
		if err := f.PrintPage(table, page); err != nil {
			t.Fatal(err)
		}
		if got := out.String(); got != want {
			t.Errorf("format %d: got %q, want %q", format, got, want)
		}
	}
}

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

func TestPrintPageWriteError(t *testing.T) {
	want := errors.New("write failed")
	for _, format := range []Format{FormatHuman, FormatPlain} {
		for _, size := range []int{1, 8192} { // final buffer flush or mid-render write
			var notes bytes.Buffer
			f := Formatter{Format: format, Writer: failingWriter{want}, Notes: &notes}
			page := Page{Rows: []object{{"id": strings.Repeat("x", size)}}, Next: "more"}
			if err := f.PrintPage(people, page); !errors.Is(err, want) || notes.Len() != 0 {
				t.Errorf("format %d, size %d: err = %v, notes = %q", format, size, err, notes.String())
			}
		}
	}
}

func TestPrintPageNoteError(t *testing.T) {
	want := errors.New("note failed")
	f := Formatter{Writer: io.Discard, Notes: failingWriter{want}}
	if err := f.PrintPage(people, Page{Rows: []object{}, Next: "more"}); !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
}

func TestPrintPageCallerBuffer(t *testing.T) {
	var out bytes.Buffer
	w := bufio.NewWriter(&out)
	f := Formatter{Writer: w}
	if err := f.PrintList(Table{}, []object{nil}); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 || w.Buffered() != 2 { // blank header and row
		t.Fatalf("wrote %q, buffered %d bytes", out.String(), w.Buffered())
	}
}

type countingWriter struct {
	io.Writer
	writes int
}

func (w *countingWriter) Write(p []byte) (int, error) {
	w.writes++
	return w.Writer.Write(p)
}

func BenchmarkPrintPage(b *testing.B) {
	file, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		b.Fatal(err)
	}
	defer file.Close()
	for _, n := range []int{25, 10000} {
		page := Page{Rows: make([]object, n)}
		for i := range page.Rows {
			page.Rows[i] = object{
				"displayName":       fmt.Sprintf("Taylor Jones %d", i),
				"userPrincipalName": fmt.Sprintf("taylor.%d@example.org", i),
				"jobTitle":          "Product Manager",
				"id":                fmt.Sprintf("778899aa-bbcc-ddee-0123-%012d", i),
			}
		}
		for name, format := range map[string]Format{"table": FormatHuman, "tsv": FormatPlain} {
			b.Run(fmt.Sprintf("users%d/%s", n, name), func(b *testing.B) {
				w := &countingWriter{Writer: file}
				f := Formatter{Format: format, Writer: w}
				b.ReportAllocs()
				for b.Loop() {
					if err := f.PrintPage(Tables["users"], page); err != nil {
						b.Fatal(err)
					}
				}
				b.ReportMetric(float64(w.writes)/float64(b.N), "writes/op")
			})
		}
	}
}
