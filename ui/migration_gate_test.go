package ui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestInteractionReadsGoThroughAccessors(t *testing.T) {
	untrackedFiles := []string{"runner.go", "focus.go", "hover.go", "scope_input.go", "damage.go", "a11y_tree.go"}
	untrackedFuncs := []string{
		"afterFrame", "processEvents", "capPress", "capMove", "capCancel",
		"capMoveUnheld", "hotHitIndex", "imeEdits", "sendTextInput", "edgeAt",
	}
	fields := []string{"focus", "hot", "active", "pointer", "focusVisible"}
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") ||
			slices.Contains(untrackedFiles, name) {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		ast.PreorderStack(file, nil, func(n ast.Node, parents []ast.Node) bool {
			if fn, ok := n.(*ast.FuncDecl); ok {
				return !slices.Contains(untrackedFuncs, fn.Name.Name) &&
					!strings.HasPrefix(strings.ToLower(fn.Name.Name), "paint")
			}
			if fn, ok := n.(*ast.FuncLit); ok {
				for _, p := range fn.Type.Params.List {
					if ptr, ok := p.Type.(*ast.StarExpr); ok {
						if sel, ok := ptr.X.(*ast.SelectorExpr); ok && sel.Sel.Name == "List" {
							if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "paint" {
								return false
							}
						}
					}
				}
			}
			sel, ok := n.(*ast.SelectorExpr)
			if !ok || !slices.Contains(fields, sel.Sel.Name) {
				return true
			}
			switch x := sel.X.(type) {
			case *ast.Ident:
				if x.Name != "c" {
					return true
				}
			case *ast.SelectorExpr:
				if x.Sel.Name != "c" {
					return true
				}
			default:
				return true
			}
			if assign, ok := parents[len(parents)-1].(*ast.AssignStmt); ok &&
				assign.Tok == token.ASSIGN && slices.Contains(assign.Lhs, ast.Expr(sel)) {
				return true
			}
			t.Errorf("%s: use a tracked accessor for %s", fset.Position(sel.Sel.Pos()), sel.Sel.Name)
			return true
		})
	}
}
