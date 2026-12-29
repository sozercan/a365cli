package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/alecthomas/kong"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/output"
)

// TestEveryCommandIsReachable fails when a command group, or a command with a
// Run method of its own, is not wired into the CLI.
func TestEveryCommandIsReachable(t *testing.T) {
	reachable := map[string]bool{}
	var walk func(node *kong.Node)
	walk = func(node *kong.Node) {
		reachable[node.Target.Type().Name()] = true
		for _, child := range node.Children {
			walk(child)
		}
	}
	walk(parse(t).Model.Node)
	paths, err := filepath.Glob("internal/commands/*.go")
	if err != nil || len(paths) == 0 {
		t.Fatalf("no command files: %v", err)
	}
	for _, path := range paths {
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for name, object := range file.Scope.Objects {
			if object.Kind == ast.Typ && strings.HasSuffix(name, "Cmd") && !reachable[name] {
				t.Errorf("%s is not part of the CLI", name)
			}
		}
	}
}

// TestToolDeclarations checks the tags that commands are declared with, which
// the compiler cannot: a change says what it did, a list has a table, and
// nothing is printed that was never given.
func TestToolDeclarations(t *testing.T) {
	declared := 0
	var walk func(node *kong.Node, top string)
	walk = func(node *kong.Node, top string) {
		for _, child := range node.Children {
			walk(child, cmp.Or(top, child.Name))
		}
		tool := node.Tag.Get("tool")
		if tool == "" {
			return
		}
		declared++
		service, ok := config.LookupService(cmp.Or(node.Tag.Get("service"), top))
		if !ok {
			t.Errorf("%s: no such service", node.FullPath())
		}
		if table := node.Tag.Get("table"); node.Tag.Has("table") && output.Tables[table].Entity == "" {
			t.Errorf("%s: no table %q", node.FullPath(), table)
		}
		// A command that words its summary itself words the outcome as well.
		isChange := commands.EffectOf(service, tool, nil) != commands.EffectRead
		if summary := node.Tag.Get("summary"); summary != "" && isChange != node.Tag.Has("done") {
			t.Errorf("%s: %s is a change: %v, but the command says what was done: %v", node.FullPath(), tool, isChange, node.Tag.Has("done"))
		}
	}
	walk(parse(t).Model.Node, "")
	if declared < 140 {
		t.Errorf("found only %d commands that declare a tool", declared)
	}
	golden, err := os.ReadFile("testdata/commands.golden")
	if err != nil {
		t.Fatal(err)
	}
	for _, unfilled := range []string{"<nil>", "%!", "{}] ", "Id}"} {
		if strings.Contains(string(golden), unfilled) {
			t.Errorf("a command prints %q", unfilled)
		}
	}
}

// parse returns the command line parser. Building it takes longer than running
// a command, so tests share one. Parsing resets the values that it read before,
// but not that they were given.
func parse(t *testing.T) *kong.Kong {
	t.Helper()
	cli, err := sharedParser()
	if err != nil {
		t.Fatal(err)
	}
	var forget func(node *kong.Node)
	forget = func(node *kong.Node) {
		for _, flag := range node.Flags {
			flag.Set = false
		}
		for _, arg := range node.Positional {
			arg.Set = false
		}
		for _, child := range node.Children {
			forget(child)
		}
	}
	forget(cli.Model.Node)
	return cli
}

var sharedParser = sync.OnceValues(func() (*kong.Kong, error) {
	return kong.New(&CLI{}, kong.Name("a365"), kong.Vars{"version": "test"})
})

// docFiles maps top-level commands whose reference is not docs/<command>.md.
var docFiles = map[string]string{
	"batch":      "README.md",
	"auth":       "README.md",
	"config":     "README.md",
	"completion": "README.md",
}

// leafCommands returns the visible leaf command paths grouped by top-level command.
func leafCommands(t *testing.T) map[string][]string {
	t.Helper()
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
	walk(parse(t).Model.Node, "", "")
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
