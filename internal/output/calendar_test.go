package output

import (
	"bytes"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
)

func TestEventPage(t *testing.T) {
	inZone(t, -5)
	at := func(wall, zone string) object {
		return object{"start": object{"dateTime": wall, "timeZone": zone}}
	}
	page := Page{Rows: []object{
		at("2026-01-15T09:00:00", "America/Los_Angeles"),
		at("2026-01-15T09:00:00", "Pacific Standard Time"),
		at("2026-07-15T09:00:00", "America/Los_Angeles"),
		at("2026-07-15T09:00:00", "Pacific Standard Time"),
		at("2026-07-15T09:00:00Z", "Pacific Standard Time"),
		at("2026-07-15T09:00:00", "Local"),
	}}
	var out bytes.Buffer
	f := Formatter{Format: FormatPlain, Writer: &out}
	if err := f.PrintPage(Tables["events"], page); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"START", "2026-01-15 12:00", "2026-01-15 09:00 Pacific Standard Time",
		"2026-07-15 11:00", "2026-07-15 09:00 Pacific Standard Time",
		"2026-07-15 04:00", "2026-07-15 09:00",
	}
	var got []string
	for line := range strings.Lines(out.String()) {
		start, _, _ := strings.Cut(line, "\t")
		got = append(got, start)
	}
	if !slices.Equal(got, want) {
		t.Errorf("starts = %q, want %q", got, want)
	}

	// A later page must resolve Local again, even on the same formatter.
	inZone(t, 3)
	out.Reset()
	if err := f.PrintPage(Tables["events"], Page{Rows: []object{at("2026-07-15T09:00:00", "Local")}}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "2026-07-15 09:00") {
		t.Errorf("second page: %q", out.String())
	}
}

func BenchmarkEventPage(b *testing.B) {
	for name, zone := range map[string]string{
		"windows": "Pacific Standard Time",
		"iana":    "America/Los_Angeles",
		"utc":     "UTC",
	} {
		for _, n := range []int{20, 1000, 10000} {
			b.Run(fmt.Sprintf("%s/%d", name, n), func(b *testing.B) {
				page := Page{Rows: make([]object, n)}
				for i := range page.Rows {
					page.Rows[i] = object{
						"start":   object{"dateTime": fmt.Sprintf("2025-02-%02dT12:30:00.0000000", 1+i%28), "timeZone": zone},
						"subject": "Quarterly update",
						"organizer": object{"emailAddress": object{
							"name":    fmt.Sprintf("Taylor Jones %d", i),
							"address": fmt.Sprintf("taylor.%d@example.org", i),
						}},
						"id": fmt.Sprintf("778899aa-bbcc-ddee-0123-%012d", i),
					}
				}
				f := Formatter{Writer: io.Discard}
				b.ReportAllocs()
				for b.Loop() {
					if err := f.PrintPage(Tables["events"], page); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
