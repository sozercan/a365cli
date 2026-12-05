package commands

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/sozercan/a365cli/internal/config"
)

// These tests enforce the command-handler conventions mechanically so they do
// not have to live in prose. A write operation is any CallToolData call whose
// tool name or action string starts with one of writeVerbs.

var writeVerbs = map[string]bool{
	"accept": true, "add": true, "bulk": true, "cancel": true, "configure": true,
	"copy": true, "create": true, "decline": true, "delete": true, "edit": true,
	"flag": true, "forward": true, "ingest": true, "move": true, "post": true,
	"remove": true, "rename": true, "reply": true, "send": true, "set": true,
	"share": true, "tentatively": true, "update": true, "upload": true,
}

var destructiveVerbs = map[string]bool{"delete": true, "remove": true}

// leadingWord returns the lowercased first word of a camelCase, snake_case, or
// space-separated identifier ("deleteListItem" -> "delete", "set license" -> "set").
func leadingWord(s string) string {
	var b strings.Builder
	for i, r := range s {
		if r == '_' || r == ' ' || r == '-' || (i > 0 && unicode.IsUpper(r)) {
			break
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

type commandSource struct {
	path string
	file *ast.File
}

func parseCommandSources(t *testing.T) (*token.FileSet, []commandSource) {
	t.Helper()
	fset := token.NewFileSet()
	var sources []commandSource
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		sources = append(sources, commandSource{path: filepath.ToSlash(path), file: file})
		return nil
	})
	if err != nil {
		t.Fatalf("parse command sources: %v", err)
	}
	return fset, sources
}

func selectorCall(node ast.Node, name string) (*ast.CallExpr, bool) {
	call, ok := node.(*ast.CallExpr)
	if !ok {
		return nil, false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != name {
		return nil, false
	}
	return call, true
}

func stringLit(expr ast.Expr) string {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return ""
	}
	s, err := strconv.Unquote(lit.Value)
	if err != nil {
		return ""
	}
	return s
}

// TestWriteOperationsAreGuarded requires every write CallToolData call to be
// preceded in the same function by a ValidateDryRun call (the --dry-run guard),
// and every destructive call to also be preceded by Confirm, after the guard.
func TestWriteOperationsAreGuarded(t *testing.T) {
	fset, sources := parseCommandSources(t)
	var problems []string

	for _, src := range sources {
		for _, decl := range src.file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || fn.Name.Name == "CallToolData" {
				continue
			}
			var dryRunPos, confirmPos []token.Pos
			var calls []*ast.CallExpr
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				if call, ok := selectorCall(node, "ValidateDryRun"); ok {
					dryRunPos = append(dryRunPos, call.Pos())
				}
				if call, ok := selectorCall(node, "Confirm"); ok {
					confirmPos = append(confirmPos, call.Pos())
				}
				if call, ok := selectorCall(node, "CallToolData"); ok && len(call.Args) >= 3 {
					calls = append(calls, call)
				}
				return true
			})
			for _, call := range calls {
				verb := leadingWord(stringLit(call.Args[1]))
				if !writeVerbs[verb] {
					verb = leadingWord(stringLit(call.Args[2]))
				}
				if !writeVerbs[verb] {
					continue
				}
				where := fset.Position(call.Pos()).String()
				guard := token.NoPos
				for _, p := range dryRunPos {
					if p < call.Pos() {
						guard = p
					}
				}
				if guard == token.NoPos {
					problems = append(problems, where+": write operation without a preceding ctx.ValidateDryRun guard")
					continue
				}
				if !destructiveVerbs[verb] {
					continue
				}
				confirmed := false
				for _, p := range confirmPos {
					if p > guard && p < call.Pos() {
						confirmed = true
					}
				}
				if !confirmed {
					problems = append(problems, where+": destructive operation without ctx.Confirm between the dry-run guard and the call")
				}
			}
		}
	}
	if len(problems) > 0 {
		t.Fatalf("command convention violations:\n%s", strings.Join(problems, "\n"))
	}
}

// TestCommandsUseSharedExecutionSeam keeps raw MCP clients out of service
// packages: handlers go through Context.CallToolData; only the shared context
// and the api explorer (custom protocol flows such as tools/list) build clients.
func TestCommandsUseSharedExecutionSeam(t *testing.T) {
	allowed := map[string]bool{"root.go": true}
	fset, sources := parseCommandSources(t)
	var problems []string
	for _, src := range sources {
		if allowed[src.path] || strings.HasPrefix(src.path, "api/") {
			continue
		}
		ast.Inspect(src.file, func(node ast.Node) bool {
			for _, name := range []string{"NewMCPClient", "ExtractContent"} {
				if call, ok := selectorCall(node, name); ok {
					problems = append(problems, fset.Position(call.Pos()).String()+": use ctx.CallToolData instead of "+name)
				}
			}
			return true
		})
	}
	if len(problems) > 0 {
		t.Fatalf("command convention violations:\n%s", strings.Join(problems, "\n"))
	}
}

// TestNoHardcodedEndpoints requires endpoints to come from config.Endpoint.
func TestNoHardcodedEndpoints(t *testing.T) {
	serverNames := map[string]string{}
	for friendly, server := range config.Servers {
		serverNames[server] = friendly
	}
	fset, sources := parseCommandSources(t)
	var problems []string
	for _, src := range sources {
		ast.Inspect(src.file, func(node ast.Node) bool {
			lit, ok := node.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			s := stringLit(lit)
			where := fset.Position(lit.Pos()).String()
			if strings.Contains(s, "agent365.svc.cloud.microsoft") {
				problems = append(problems, where+": hardcoded gateway URL; use config.Endpoint")
			}
			if friendly, ok := serverNames[s]; ok {
				problems = append(problems, where+": hardcoded server name "+strconv.Quote(s)+"; use config.Endpoint("+strconv.Quote(friendly)+")")
			}
			return true
		})
	}
	if len(problems) > 0 {
		t.Fatalf("command convention violations:\n%s", strings.Join(problems, "\n"))
	}
}
