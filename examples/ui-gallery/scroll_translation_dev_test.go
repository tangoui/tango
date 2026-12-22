//go:build tango_dev

package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tangoui/tango/internal/corehook"
)

// Drive the production registrations with real gallery closures and require
// both probes to have succeeded at least once for each registration.
func TestPaintRegistryTranslation(t *testing.T) {
	files, err := filepath.Glob("../../ui/*.go")
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]bool{}
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if ok && (sel.Sel.Name == "registerScrollPainter" || sel.Sel.Name == "registerScrollOver" || sel.Sel.Name == "registerScrollPainterIf") {
				if filepath.Base(path) == "paint_layer_registry.go" && sel.Sel.Name == "registerScrollPainterIf" {
					return true
				}
				expected[strings.Trim(call.Args[0].(*ast.BasicLit).Value, "\"")] = false
			}
			return true
		})
	}
	if len(expected) == 0 {
		t.Fatal("no gallery registrations")
	}
	observe := func(key, problem string) {
		if problem != "" {
			t.Errorf("%s: %s", key, problem)
		}
		expected[key] = true
	}
	runGalleryScrollCoverage(t, func(r any) { corehook.ObserveTranslationChecks(r, observe) })
	for key, seen := range expected {
		if !seen {
			t.Errorf("missing translation check for %s", key)
		}
	}
}
