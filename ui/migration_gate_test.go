package ui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestChildContentAPIsUseClosureScope(t *testing.T) {
	exceptions := map[string]string{
		"context.go:Disabled":                     "applies inherited state within the caller's scope",
		"internal/reactive/observer.go:TrackMore": "attributes reads to an existing observer",
		"nav_grid.go:Body":                        "collects column descriptors before building their content",
		"nav_splitter.go:Body":                    "collects pane descriptors before building their content",
		"p2d_form.go:OnReset":                     "invokes an event callback",
		"runner.go:Post":                          "dispatches a UI-thread task",
	}
	files := token.NewFileSet()
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || !fn.Name.IsExported() {
				continue
			}
			if exceptions[filepath.ToSlash(path)+":"+fn.Name.Name] != "" {
				continue
			}
			params := make(map[string]bool)
			for _, p := range fn.Type.Params.List {
				ft, ok := p.Type.(*ast.FuncType)
				if !ok || len(ft.Params.List) != 0 || ft.Results != nil && len(ft.Results.List) != 0 {
					continue
				}
				for _, name := range p.Names {
					params[name.Name] = true
				}
			}
			if len(params) == 0 {
				continue
			}
			ast.PreorderStack(fn.Body, nil, func(node ast.Node, parents []ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				id, ok := call.Fun.(*ast.Ident)
				if !ok || !params[id.Name] {
					return true
				}
				for _, parent := range parents {
					if call, ok := parent.(*ast.CallExpr); ok {
						if sel, ok := call.Fun.(*ast.SelectorExpr); ok && (sel.Sel.Name == "body" || sel.Sel.Name == "closureScope" || sel.Sel.Name == "Body") {
							return true
						}
					}
				}
				t.Errorf("%s: %s calls content callback %s outside a closure scope", files.Position(id.Pos()), fn.Name, id)
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestInteractionReadsGoThroughAccessors(t *testing.T) {
	untrackedFiles := []string{"runner.go", "focus.go", "hover.go", "scope_input.go", "damage.go", "a11y_tree.go"}
	untrackedFuncs := []string{
		"afterFrame", "processEvents", "capPress", "capMove", "capCancel",
		"capMoveUnheld", "hotHitIndex", "imeEdits", "sendTextInput", "edgeAt", "interact",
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

// TestNoLegacyInvalidation checks the framework and its in-tree callers.
func TestNoLegacyInvalidation(t *testing.T) {
	fset := token.NewFileSet()
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch {
			case d.Name() == ".git", path == "../cmd/tan/templates":
				return filepath.SkipDir
			case strings.HasPrefix(path, "../site/") && path != "../site/tools" && path != "../site/tools/playground":
				return filepath.SkipDir
			case strings.HasPrefix(path, "../skills/") && path != "../skills/tango" && path != "../skills/tango/examples" && path != "../skills/tango/examples/native-tray-timer":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		uiImports := map[string]bool{}
		for _, imp := range f.Imports {
			target, _ := strconv.Unquote(imp.Path.Value)
			if target == "github.com/tangoui/tango/ui" {
				name := "ui"
				if imp.Name != nil {
					name = imp.Name.Name
				}
				uiImports[name] = true
			}
		}
		ast.PreorderStack(f, nil, func(n ast.Node, parents []ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			switch sel.Sel.Name {
			case "State":
				if pkg, ok := sel.X.(*ast.Ident); ok && uiImports[pkg.Name] {
					t.Errorf("%s: public ui.State", fset.Position(sel.Pos()))
				}
			case "Invalidate", "Invalidator", "invalid":
				if contextSelector(sel.X, parents, uiImports, filepath.Dir(path) == "../ui") {
					t.Errorf("%s: legacy Context.%s", fset.Position(sel.Pos()), sel.Sel.Name)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func contextSelector(receiver ast.Expr, parents []ast.Node, uiImports map[string]bool, inUI bool) bool {
	switch recv := receiver.(type) {
	case *ast.Ident:
		for i := len(parents) - 1; i >= 0; i-- {
			var lists []*ast.FieldList
			switch fn := parents[i].(type) {
			case *ast.FuncDecl:
				lists = []*ast.FieldList{fn.Recv, fn.Type.Params}
			case *ast.FuncLit:
				lists = []*ast.FieldList{fn.Type.Params}
			}
			for _, list := range lists {
				if list == nil {
					continue
				}
				for _, f := range list.List {
					for _, id := range f.Names {
						if id.Name != recv.Name {
							continue
						}
						ptr, ok := f.Type.(*ast.StarExpr)
						if !ok {
							return false
						}
						switch typ := ptr.X.(type) {
						case *ast.Ident:
							return inUI && typ.Name == "Context"
						case *ast.SelectorExpr:
							pkg, ok := typ.X.(*ast.Ident)
							return ok && uiImports[pkg.Name] && typ.Sel.Name == "Context"
						}
					}
				}
			}
		}
		return inUI && (recv.Name == "c" || recv.Name == "ctx")
	case *ast.SelectorExpr:
		return (inUI || len(uiImports) != 0) && (recv.Sel.Name == "c" || recv.Sel.Name == "ctx")
	case *ast.CallExpr:
		if method, ok := recv.Fun.(*ast.SelectorExpr); ok {
			return method.Sel.Name == "Context" && len(recv.Args) == 0
		}
	}
	return false
}

func TestNoDataVersion(t *testing.T) {
	removed := func(name string) bool { return name == "DataVersion" || name == "AppendFrom" }
	for _, root := range []string{".", "../examples", "../site/tools"} {
		files := token.NewFileSet()
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") {
				return err
			}
			file, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			ast.Inspect(file, func(node ast.Node) bool {
				switch n := node.(type) {
				case *ast.FuncDecl:
					if removed(n.Name.Name) {
						t.Errorf("%s declares removed API %s", files.Position(n.Pos()), n.Name.Name)
					}
				case *ast.SelectorExpr:
					if removed(n.Sel.Name) {
						t.Errorf("%s refers to removed API %s", files.Position(n.Pos()), n.Sel.Name)
					}
				case *ast.CallExpr:
					if name, ok := n.Fun.(*ast.Ident); ok && removed(name.Name) {
						t.Errorf("%s calls removed API %s", files.Position(n.Pos()), name.Name)
					}
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Error(err)
		}
	}
}
