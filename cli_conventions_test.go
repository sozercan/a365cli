package main

import (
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

// TestEveryCommandIsDocumented requires each visible leaf command to appear
// (as `a365 <path>` or `<path>`) in its service reference doc, so docs cannot
// drift from the command tree.
func TestEveryCommandIsDocumented(t *testing.T) {
	parser, err := kong.New(&CLI{}, kong.Name("a365"))
	if err != nil {
		t.Fatal(err)
	}
	docs := map[string]string{}
	var missing []string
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
		if children > 0 || node.Parent == nil {
			return
		}
		docPath, ok := docFiles[top]
		if !ok {
			docPath = filepath.Join("docs", top+".md")
		}
		content, ok := docs[docPath]
		if !ok {
			raw, err := os.ReadFile(docPath)
			if err != nil {
				t.Fatalf("read %s: %v", docPath, err)
			}
			content = string(raw)
			docs[docPath] = content
		}
		if !regexp.MustCompile(`(^|[^\w-])` + regexp.QuoteMeta(path) + `($|[^\w-])`).MatchString(content) {
			missing = append(missing, docPath+": "+path)
		}
	}
	walk(parser.Model.Node, "", "")
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("commands missing from their reference docs:\n%s", strings.Join(missing, "\n"))
	}
}
