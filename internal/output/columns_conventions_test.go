package output

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestColumnWidthConventions keeps table widths consistent across services:
// names 30-40, IDs 36 (GUIDs) or 0 (unlimited, for longer opaque IDs),
// dates and types 10.
func TestColumnWidthConventions(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	checked := 0
	var problems []string
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			lit, ok := node.(*ast.CompositeLit)
			if !ok {
				return true
			}
			header, width := "", -1
			for _, elt := range lit.Elts {
				kv, ok := elt.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				key, _ := kv.Key.(*ast.Ident)
				val, _ := kv.Value.(*ast.BasicLit)
				if key == nil || val == nil {
					continue
				}
				switch key.Name {
				case "Header":
					header, _ = strconv.Unquote(val.Value)
				case "Width":
					width, _ = strconv.Atoi(val.Value)
				}
			}
			if header == "" || width < 0 {
				return true
			}
			checked++
			ok = true
			switch {
			case header == "NAME" || strings.HasSuffix(header, " NAME"):
				ok = width >= 30 && width <= 40
			case header == "ID":
				ok = width == 36 || width == 0
			case header == "DATE" || header == "CREATED" || header == "UPDATED" || header == "MODIFIED" || header == "TYPE":
				ok = width == 10
			}
			if !ok {
				problems = append(problems, fset.Position(lit.Pos()).String()+": "+header+" width "+strconv.Itoa(width))
			}
			return true
		})
	}
	if checked == 0 {
		t.Fatal("found no Column literals to check")
	}
	if len(problems) > 0 {
		t.Fatalf("column width convention violations (names 30-40, ID 36 or 0, dates/types 10):\n%s", strings.Join(problems, "\n"))
	}
}
