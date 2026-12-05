package main

import (
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/alecthomas/kong"
)

// TestEveryCommandPackageIsRegistered fails when a new service package under
// internal/commands/ is not imported (and therefore not wired into CLI) here.
func TestEveryCommandPackageIsRegistered(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "main.go", nil, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	imported := map[string]bool{}
	for _, imp := range file.Imports {
		path, _ := strconv.Unquote(imp.Path.Value)
		imported[path] = true
	}
	entries, err := os.ReadDir("internal/commands")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pkg := "github.com/sozercan/a365cli/internal/commands/" + entry.Name()
		if !imported[pkg] {
			t.Errorf("%s is not registered in main.go CLI", pkg)
		}
	}
}

// docFiles maps top-level commands whose reference is not docs/<command>.md.
var docFiles = map[string]string{
	"auth":       "README.md",
	"config":     "README.md",
	"completion": "README.md",
}

// leafCommands returns the visible leaf command paths grouped by top-level command.
func leafCommands(t *testing.T) map[string][]string {
	t.Helper()
	parser, err := kong.New(&CLI{}, kong.Name("a365"))
	if err != nil {
		t.Fatal(err)
	}
	leaves := map[string][]string{}
	var walk func(node *kong.Node, top, path string)
	walk = func(node *kong.Node, top, path string) {
		children := 0
		for _, child := range node.Children {
			if child.Type != kong.CommandNode || child.Hidden {
				continue
			}
			children++
			next := top
			if next == "" {
				next = child.Name
			}
			walk(child, next, strings.TrimSpace(path+" "+child.Name))
		}
		if children == 0 && node.Parent != nil {
			leaves[top] = append(leaves[top], path)
		}
	}
	walk(parser.Model.Node, "", "")
	return leaves
}

func docPathFor(top string) string {
	if p, ok := docFiles[top]; ok {
		return p
	}
	return filepath.Join("docs", top+".md")
}

// TestEveryCommandIsDocumented requires each visible leaf command to appear
// (as `a365 <path>` or `<path>`) in its service reference doc, so docs cannot
// drift from the command tree.
func TestEveryCommandIsDocumented(t *testing.T) {
	var missing []string
	for top, paths := range leafCommands(t) {
		raw, err := os.ReadFile(docPathFor(top))
		if err != nil {
			t.Fatalf("read %s: %v", docPathFor(top), err)
		}
		for _, path := range paths {
			if !regexp.MustCompile(`(^|[^\w-])` + regexp.QuoteMeta(path) + `($|[^\w-])`).Match(raw) {
				missing = append(missing, docPathFor(top)+": "+path)
			}
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("commands missing from their reference docs:\n%s", strings.Join(missing, "\n"))
	}
}

var readmeServiceRow = regexp.MustCompile(`(?m)^\| \[[^\]]+\]\(docs/([a-z0-9-]+)\.md\) \|[^|]*\| *(\d+) *\|`)

// TestReadmeServiceTableMatchesCLI keeps the README services table (one row per
// service, with its command count) and the headline service count in sync.
func TestReadmeServiceTableMatchesCLI(t *testing.T) {
	raw, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	readme := string(raw)
	leaves := leafCommands(t)
	rows := map[string]bool{}
	for _, m := range readmeServiceRow.FindAllStringSubmatch(readme, -1) {
		top, want := m[1], m[2]
		rows[top] = true
		if got := strconv.Itoa(len(leaves[top])); got != want {
			t.Errorf("README lists %s commands for %s; the CLI has %s", want, top, got)
		}
	}
	for top := range leaves {
		if _, ok := docFiles[top]; !ok && !rows[top] {
			t.Errorf("README services table has no row for %s", top)
		}
	}
	if want := fmt.Sprintf("**%d M365 services**", len(rows)); !strings.Contains(readme, want) {
		t.Errorf("README headline should read %s", want)
	}
}
