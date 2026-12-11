package commands

import (
	"go/ast"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/sozercan/a365cli/internal/mcp"
)

// snapshotPath is the live tool-schema snapshot maintained with
// `a365 api coverage --write` (see docs/api-explorer.md).
const snapshotPath = "../../testdata/mcp-tools.json"

// unavailableServices have command call sites but no published schemas in the
// snapshot, because their servers did not list tools for the snapshot account.
// Anything else missing from the snapshot fails the contract test.
var unavailableServices = map[string]string{
	"admin365": "server reports 'MCP server not found' and lists no tools",
	"nlweb":    "initialize returns 403 invalid_audience",
	"tasks":    "initialize returns 403 invalid_audience",
}

// toolCallSite is one ctx.CallToolData or ctx.ValidateDryRun call with the
// service, candidate tool names, and argument keys resolved statically.
type toolCallSite struct {
	where   string
	service string
	tools   []string
	keys    map[string]bool
	// dynamic is set when some argument keys could not be resolved; key
	// checks are skipped for the call but the tool name is still checked.
	dynamic bool
}

// TestToolCallsMatchSnapshotSchemas checks every command call site against the
// schemas the servers publish: the tool must exist, every required argument
// must be sent, and no argument the tool does not declare may be sent. This
// catches server-side contract drift that hand-written test schemas cannot.
func TestToolCallsMatchSnapshotSchemas(t *testing.T) {
	snap, err := mcp.LoadSnapshot(snapshotPath)
	if err != nil {
		t.Fatalf("load snapshot: %v", err)
	}
	sites := collectToolCallSites(t)
	if len(sites) < 200 {
		t.Fatalf("found only %d tool call sites; the AST scan is likely broken", len(sites))
	}

	var problems []string
	called := map[string]map[string]bool{}
	checked, dynamic := 0, 0
	for _, site := range sites {
		server, ok := snap[site.service]
		if !ok || len(server.Tools) == 0 {
			if _, known := unavailableServices[site.service]; !known {
				problems = append(problems, site.where+": service "+site.service+" has no tools in the snapshot; refresh it or list the service in unavailableServices")
			}
			continue
		}
		schemas := map[string]map[string]any{}
		for _, tool := range server.Tools {
			schema, _ := tool.InputSchema.(map[string]any)
			schemas[tool.Name] = schema
		}
		if called[site.service] == nil {
			called[site.service] = map[string]bool{}
		}
		for _, name := range site.tools {
			called[site.service][name] = true
		}
		if site.dynamic {
			dynamic++
		} else {
			checked++
		}
		problems = append(problems, siteProblems(site, schemas)...)
	}

	for _, service := range sortedKeys(toSet(snap)) {
		var unwired []string
		for _, tool := range snap[service].Tools {
			if !called[service][tool.Name] {
				unwired = append(unwired, tool.Name)
			}
		}
		if len(unwired) > 0 {
			t.Logf("%s: %d published tool(s) without a command: %s", service, len(unwired), strings.Join(unwired, ", "))
		}
	}
	t.Logf("checked %d call sites; %d with unresolved argument keys", checked, dynamic)
	if len(problems) > 0 {
		sort.Strings(problems)
		t.Fatalf("tool calls disagree with %s (refresh it with `a365 api coverage --write` if the server changed):\n%s", snapshotPath, strings.Join(problems, "\n"))
	}
}

// siteProblems checks one call site against its service's published schemas:
// every candidate tool must exist, every required argument must be sent, and
// no argument may be sent that none of the candidate tools declares (a tool
// that declares no properties accepts no arguments). Argument checks are
// skipped for sites whose keys could not be resolved statically.
func siteProblems(site toolCallSite, schemas map[string]map[string]any) []string {
	var problems []string
	label := site.service + "/" + strings.Join(site.tools, "|")
	declared := map[string]bool{}
	var required [][]string
	found := 0
	for _, name := range site.tools {
		schema, ok := schemas[name]
		if !ok {
			problems = append(problems, site.where+": tool "+site.service+"/"+name+" is not published by the server")
			continue
		}
		found++
		props, _ := schema["properties"].(map[string]any)
		for key := range props {
			declared[key] = true
		}
		var req []string
		for _, r := range asSlice(schema["required"]) {
			if s, ok := r.(string); ok {
				req = append(req, s)
			}
		}
		required = append(required, req)
	}
	if site.dynamic || found == 0 {
		return problems
	}
	for _, req := range required {
		for _, key := range req {
			if !site.keys[key] {
				problems = append(problems, site.where+": "+label+" never sends required argument "+strconv.Quote(key))
			}
		}
	}
	for _, key := range sortedKeys(site.keys) {
		if !declared[key] {
			problems = append(problems, site.where+": "+label+" sends undeclared argument "+strconv.Quote(key))
		}
	}
	return problems
}

// A tool with no declared properties takes no arguments, so sending one is
// drift, not something to skip.
func TestSiteProblemsRejectsArgumentsForZeroArgTool(t *testing.T) {
	schemas := map[string]map[string]any{"getSensitivityLabels": {"type": "object"}}
	site := toolCallSite{where: "x.go:1", service: "sharepoint", tools: []string{"getSensitivityLabels"}, keys: map[string]bool{"siteId": true}}
	if got := siteProblems(site, schemas); len(got) != 1 || !strings.Contains(got[0], `undeclared argument "siteId"`) {
		t.Fatalf("problems = %q, want one undeclared-argument problem", got)
	}
	site.keys = map[string]bool{}
	if got := siteProblems(site, schemas); len(got) != 0 {
		t.Fatalf("problems = %q, want none for a call without arguments", got)
	}
}

func asSlice(v any) []any {
	s, _ := v.([]any)
	return s
}

func toSet(s mcp.Snapshot) map[string]bool {
	out := make(map[string]bool, len(s))
	for k := range s {
		out[k] = true
	}
	return out
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// commandPackage holds what the resolver needs from one service package.
type commandPackage struct {
	consts    map[string]string
	funcs     map[string]*ast.FuncDecl
	endpoints map[string]string // helper func name -> service alias
}

func collectToolCallSites(t *testing.T) []toolCallSite {
	t.Helper()
	fset, sources := parseCommandSources(t)

	byDir := map[string][]commandSource{}
	for _, src := range sources {
		dir := filepath.Dir(src.path)
		if dir == "." || dir == "api" {
			continue // shared seam and raw explorer calls
		}
		byDir[dir] = append(byDir[dir], src)
	}

	var sites []toolCallSite
	for _, dir := range sortedKeys(dirSet(byDir)) {
		pkg := indexPackage(byDir[dir])
		for _, src := range byDir[dir] {
			for _, decl := range src.file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Body == nil {
					continue
				}
				ast.Inspect(fn.Body, func(node ast.Node) bool {
					argIdx := 0
					call, ok := selectorCall(node, "CallToolData")
					if ok {
						argIdx = 3
					} else if call, ok = selectorCall(node, "ValidateDryRun"); ok {
						argIdx = 4
					} else {
						return true
					}
					if len(call.Args) <= argIdx {
						return true
					}
					site := toolCallSite{
						where:   fset.Position(call.Pos()).String(),
						service: pkg.endpointService(call.Args[0]),
						tools:   pkg.toolNames(call.Args[1], fn.Body),
						keys:    map[string]bool{},
					}
					if site.service == "" || len(site.tools) == 0 {
						t.Errorf("%s: cannot resolve endpoint or tool name statically", site.where)
						return true
					}
					site.dynamic = !pkg.argKeys(call.Args[argIdx], fn.Body, site.keys, 0)
					sites = append(sites, site)
					return true
				})
			}
		}
	}
	return sites
}

func dirSet(m map[string][]commandSource) map[string]bool {
	out := make(map[string]bool, len(m))
	for k := range m {
		out[k] = true
	}
	return out
}

func indexPackage(files []commandSource) *commandPackage {
	pkg := &commandPackage{consts: map[string]string{}, funcs: map[string]*ast.FuncDecl{}, endpoints: map[string]string{}}
	for _, src := range files {
		for _, decl := range src.file.Decls {
			switch d := decl.(type) {
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					for i, name := range vs.Names {
						if i < len(vs.Values) {
							if s := stringLit(vs.Values[i]); s != "" {
								pkg.consts[name.Name] = s
							}
						}
					}
				}
			case *ast.FuncDecl:
				if d.Recv == nil && d.Body != nil {
					pkg.funcs[d.Name.Name] = d
				}
			}
		}
	}
	for name, fn := range pkg.funcs {
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			if call, ok := selectorCall(node, "Endpoint"); ok && len(call.Args) == 1 {
				pkg.endpoints[name] = stringLit(call.Args[0])
			}
			return true
		})
	}
	return pkg
}

func (p *commandPackage) str(expr ast.Expr) string {
	if s := stringLit(expr); s != "" {
		return s
	}
	if id, ok := expr.(*ast.Ident); ok {
		return p.consts[id.Name]
	}
	return ""
}

func (p *commandPackage) endpointService(expr ast.Expr) string {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return ""
	}
	switch fn := call.Fun.(type) {
	case *ast.Ident:
		return p.endpoints[fn.Name]
	case *ast.SelectorExpr:
		if fn.Sel.Name == "Endpoint" && len(call.Args) == 1 {
			return stringLit(call.Args[0])
		}
	}
	return ""
}

// toolNames resolves a literal, a constant, or a local variable assigned
// string literals (tool selected by flags) to the candidate tool names.
func (p *commandPackage) toolNames(expr ast.Expr, body *ast.BlockStmt) []string {
	if s := p.str(expr); s != "" {
		return []string{s}
	}
	id, ok := expr.(*ast.Ident)
	if !ok {
		return nil
	}
	seen := map[string]bool{}
	ast.Inspect(body, func(node ast.Node) bool {
		if assign, ok := node.(*ast.AssignStmt); ok {
			for i, lhs := range assign.Lhs {
				if l, ok := lhs.(*ast.Ident); ok && l.Name == id.Name && i < len(assign.Rhs) {
					if s := p.str(assign.Rhs[i]); s != "" {
						seen[s] = true
					}
				}
			}
		}
		return true
	})
	return sortedKeys(seen)
}

// argKeys adds every key the args expression may contain. It returns false
// when some keys cannot be resolved statically.
func (p *commandPackage) argKeys(expr ast.Expr, body *ast.BlockStmt, keys map[string]bool, depth int) bool {
	if depth > 4 {
		return false
	}
	switch e := expr.(type) {
	case *ast.CompositeLit:
		ok := true
		for _, elt := range e.Elts {
			kv, isKV := elt.(*ast.KeyValueExpr)
			if !isKV {
				continue
			}
			if k := p.str(kv.Key); k != "" {
				keys[k] = true
			} else {
				ok = false
			}
		}
		return ok
	case *ast.Ident:
		if e.Name == "nil" {
			return true
		}
		return p.varKeys(e.Name, body, keys, depth)
	case *ast.CallExpr:
		fn, isIdent := e.Fun.(*ast.Ident)
		if !isIdent || p.funcs[fn.Name] == nil {
			return false
		}
		decl := p.funcs[fn.Name]
		ok := true
		ast.Inspect(decl.Body, func(node ast.Node) bool {
			if ret, isRet := node.(*ast.ReturnStmt); isRet {
				for _, res := range ret.Results {
					if res, isLit := res.(*ast.Ident); isLit && res.Name == "nil" {
						continue
					}
					if isMapExpr(res) {
						ok = p.argKeys(res, decl.Body, keys, depth+1) && ok
					}
				}
			}
			return true
		})
		return ok
	}
	return false
}

// isMapExpr filters return values to the ones that can carry argument maps
// (skipping error values in multi-value returns).
func isMapExpr(expr ast.Expr) bool {
	switch e := expr.(type) {
	case *ast.CompositeLit:
		_, ok := e.Type.(*ast.MapType)
		return ok
	case *ast.Ident:
		return e.Name != "err"
	case *ast.CallExpr:
		return true
	}
	return false
}

// varKeys collects keys assigned to a map variable: its initializers, index
// assignments, and keys added by same-package helpers it is passed to.
func (p *commandPackage) varKeys(name string, body *ast.BlockStmt, keys map[string]bool, depth int) bool {
	ok := true
	ast.Inspect(body, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.AssignStmt:
			for i, lhs := range n.Lhs {
				switch l := lhs.(type) {
				case *ast.Ident:
					if l.Name == name && i < len(n.Rhs) && len(n.Lhs) == len(n.Rhs) {
						ok = p.argKeys(n.Rhs[i], body, keys, depth+1) && ok
					}
					if l.Name == name && len(n.Lhs) != len(n.Rhs) && len(n.Rhs) == 1 {
						ok = p.argKeys(n.Rhs[0], body, keys, depth+1) && ok
					}
				case *ast.IndexExpr:
					if x, isIdent := l.X.(*ast.Ident); isIdent && x.Name == name {
						if k := p.str(l.Index); k != "" {
							keys[k] = true
						} else {
							ok = false
						}
					}
				}
			}
		case *ast.ValueSpec:
			for i, id := range n.Names {
				if id.Name == name && i < len(n.Values) {
					ok = p.argKeys(n.Values[i], body, keys, depth+1) && ok
				}
			}
		case *ast.CallExpr:
			fn, isIdent := n.Fun.(*ast.Ident)
			if !isIdent || p.funcs[fn.Name] == nil {
				if sel, isSel := n.Fun.(*ast.SelectorExpr); isSel && sel.Sel.Name == "Copy" {
					if len(n.Args) == 2 {
						if dst, isIdent := n.Args[0].(*ast.Ident); isIdent && dst.Name == name {
							ok = p.argKeys(n.Args[1], body, keys, depth+1) && ok
						}
					}
				}
				return true
			}
			decl := p.funcs[fn.Name]
			for i, arg := range n.Args {
				if a, isIdent := arg.(*ast.Ident); isIdent && a.Name == name {
					if param := paramName(decl, i); param != "" && depth < 4 {
						ok = p.varKeys(param, decl.Body, keys, depth+1) && ok
					}
				}
			}
		}
		return true
	})
	return ok
}

func paramName(fn *ast.FuncDecl, idx int) string {
	i := 0
	for _, field := range fn.Type.Params.List {
		for _, name := range field.Names {
			if i == idx {
				return name.Name
			}
			i++
		}
	}
	return ""
}
