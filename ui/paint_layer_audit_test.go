package ui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// Audited assignments are explicit. Inspect the literal or method body, not
// the surrounding builder (which may legitimately handle pointer input).
func TestScrollPainterAudit(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	methods := map[string]*ast.BlockStmt{}
	globals := map[string]bool{}
	var roots []*ast.File
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		roots = append(roots, file)
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.GenDecl:
				if d.Tok == token.VAR {
					for _, spec := range d.Specs {
						for _, name := range spec.(*ast.ValueSpec).Names {
							globals[name.Name] = name.Name != "_"
						}
					}
				}
			case *ast.FuncDecl:
				key := d.Name.Name
				if d.Recv != nil {
					recv := d.Recv.List[0].Type
					if star, ok := recv.(*ast.StarExpr); ok {
						recv = star.X
					}
					id, ok := recv.(*ast.Ident)
					if !ok {
						continue
					}
					key = id.Name + "." + key
				}
				methods[key] = d.Body
			}
		}
	}
	// Only the original table row and cell assignments predate the registry.
	legacy := 0
	checked := map[string]bool{}
	for _, file := range roots {
		ast.Inspect(file, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				for i, lhs := range x.Lhs {
					field, ok := lhs.(*ast.SelectorExpr)
					if !ok || field.Sel.Name != "translationInvariantPaint" {
						continue
					}
					if i < len(x.Rhs) {
						if v, ok := x.Rhs[i].(*ast.Ident); ok {
							if v.Name == "false" {
								continue
							}
							if v.Name == "true" && fset.Position(lhs.Pos()).Filename == "table_body.go" {
								legacy++
								continue
							}
						}
					}
					t.Errorf("%s: use the audited painter registry", fset.Position(lhs.Pos()))
				}
			case *ast.KeyValueExpr:
				if id, ok := x.Key.(*ast.Ident); ok && id.Name == "translationInvariantPaint" {
					t.Errorf("%s: use the audited painter registry", fset.Position(id.Pos()))
				}
			case *ast.Ident:
				if x.Name == "registeredScrollPaint" && fset.Position(x.Pos()).Filename != "paint_layer_registry.go" {
					t.Errorf("%s: use the audited painter registry", fset.Position(x.Pos()))
				}
			}
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			id, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || id.Sel.Name != "registerScrollPainter" && id.Sel.Name != "registerScrollOver" && id.Sel.Name != "registerScrollPainterIf" {
				return true
			}
			pos := fset.Position(call.Pos())
			if pos.Filename == "paint_layer_registry.go" && id.Sel.Name == "registerScrollPainterIf" {
				return true
			}
			label, ok := call.Args[0].(*ast.BasicLit)
			if !ok {
				t.Errorf("%s: missing painter name", pos)
				return true
			}
			key := strings.Trim(label.Value, "\"")
			if checked[key] {
				t.Errorf("%s: duplicate painter %s", pos, key)
			}
			checked[key] = true
			var body *ast.BlockStmt
			switch fn := call.Args[len(call.Args)-1].(type) {
			case *ast.FuncLit:
				body = fn.Body
			case *ast.SelectorExpr:
				if strings.HasSuffix(key, "."+fn.Sel.Name) {
					body = methods[key]
				}
			}
			if body == nil {
				t.Errorf("%s: cannot audit %s", pos, key)
				return true
			}
			ast.Inspect(body, func(n ast.Node) bool {
				switch expr := n.(type) {
				case *ast.SelectorExpr:
					switch expr.Sel.Name {
					case "vis", "now", "Now", "Since", "Until", "WakeAt", "WindowRect", "WindowSize", "abs", "scr", "RectOf", "oldPaintRect", "nextPaintRect", "screenRect", "pointerPos", "Pointer", "pointerOver", "pointerInHoveredParent", "paintClipped", "Damage", "Invalidate", "wakeAt", "readPaintOption":
						t.Errorf("%s: %s reads %s", fset.Position(expr.Pos()), key, expr.Sel.Name)
					}
					return true
				case *ast.Ident:
					if expr.Name == "vis" || globals[expr.Name] && (expr.Obj == nil || file.Scope.Lookup(expr.Name) == expr.Obj) {
						t.Errorf("%s: %s uses %s", fset.Position(expr.Pos()), key, expr.Name)
					}
				}
				return true
			})
			return true
		})
	}
	if legacy > 2 {
		t.Error("new table painters must use the audited registry")
	}
	if len(checked) == 0 {
		t.Error("no registered scroll painters found")
	}
}
