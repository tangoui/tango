//go:build tango_dev

package ui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// Raw field reads do not call into Context. Check painter source so the
// guard also sees reads that would remain invisible during an execution.
func TestPaintInputReadsUseTrackedAccessors(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			var typ *ast.FuncType
			var body *ast.BlockStmt
			switch n := n.(type) {
			case *ast.FuncDecl:
				typ, body = n.Type, n.Body
			case *ast.FuncLit:
				typ, body = n.Type, n.Body
			default:
				return true
			}
			if body == nil || !hasPaintListParameter(typ.Params) {
				return true
			}
			ast.Inspect(body, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if ok && directPaintInputField(sel) {
					t.Errorf("%s: paint input %s bypasses dependency tracking", fset.Position(sel.Pos()), sel.Sel.Name)
				}
				return true
			})
			return false
		})
	}
}

func hasPaintListParameter(params *ast.FieldList) bool {
	for _, param := range params.List {
		ptr, ok := param.Type.(*ast.StarExpr)
		if !ok {
			continue
		}
		sel, ok := ptr.X.(*ast.SelectorExpr)
		if ok && sel.Sel.Name == "List" {
			pkg, ok := sel.X.(*ast.Ident)
			if ok && pkg.Name == "paint" {
				return true
			}
		}
	}
	return false
}

func directPaintInputField(sel *ast.SelectorExpr) bool {
	switch sel.Sel.Name {
	case "focus", "focusVisible", "hot", "active", "pointer", "pointerIn", "pointerMods", "winBlurred":
	default:
		return false
	}
	switch recv := sel.X.(type) {
	case *ast.Ident:
		return recv.Name == "c" || recv.Name == "ctx"
	case *ast.SelectorExpr:
		return recv.Sel.Name == "c" || recv.Sel.Name == "context"
	}
	return false
}
