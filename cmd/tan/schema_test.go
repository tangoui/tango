package main

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"
)

// TestConfigSchema keeps tan.schema.json, the JSON Schema of tan.json that
// editors use for completion (published at SchemaURL), in step with Config:
// the properties come from the json tags, the descriptions from the field
// comments. Run "go test -run TestConfigSchema -update" after changing
// Config. Fields are only added, never removed; a renamed field keeps
// parsing under its old name (docs/release.md).
func TestConfigSchema(t *testing.T) {
	got := configSchema(t)
	const path = "tan.schema.json"
	if *updateGolden {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test -run TestConfigSchema -update)", err)
	}
	want = bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))
	if !bytes.Equal(want, got) {
		t.Errorf("tan.schema.json is stale: run go test -run TestConfigSchema -update and review the diff\n%s", lineDiff(string(want), string(got)))
	}
}

// TestConfigSchemaParses checks that a tan.json with "$schema" parses.
func TestConfigSchemaParses(t *testing.T) {
	c, err := ParseConfig([]byte(`{"$schema": "` + SchemaURL + `", "name": "Hello", "id": "com.example.hello", "version": "1.0.0"}`))
	if err != nil {
		t.Fatal(err)
	}
	if c.Schema != SchemaURL {
		t.Fatalf("$schema: %q", c.Schema)
	}
	_, err = ParseConfig([]byte(`{"name": "Hello", "id": "com.example.hello", "version": "1.0.0", "frontend": {"fromTheFuture": 1}}`))
	if err == nil || !strings.Contains(err.Error(), "newer tan") {
		t.Fatalf("unknown field: %v", err)
	}
}

// schemaEnums are the closed value sets validate enforces.
var schemaEnums = map[string][]string{
	"FileAssociation.Role":          {"editor", "viewer"},
	"NSISInstaller.Scope":           {"user", "machine"},
	"NSISInstaller.DesktopShortcut": {"ask", "always", "never"},
}

func configSchema(t *testing.T) []byte {
	t.Helper()
	docs := fieldDocs(t)
	defs := map[string]any{}
	var typeSchema func(rt reflect.Type, key string) map[string]any
	structRef := func(rt reflect.Type) map[string]any {
		name := rt.Name()
		if _, ok := defs[name]; !ok {
			defs[name] = nil // reserve against recursion
			props := map[string]any{}
			var required []string
			for f := range rt.Fields() {
				tag := f.Tag.Get("json")
				if !f.IsExported() || tag == "-" {
					continue
				}
				jname, opts, _ := strings.Cut(tag, ",")
				if jname == "" {
					jname = f.Name
				}
				key := name + "." + f.Name
				s := typeSchema(f.Type, key)
				if d := docs[key]; d != "" {
					s["description"] = d
				}
				props[jname] = s
				if !strings.Contains(opts, "omit") {
					required = append(required, jname)
				}
			}
			d := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
			if name == "Config" {
				d["additionalProperties"] = true // application-defined top-level keys
				// Reserve case-folded variants just as encoding/json does.
				aliases := make(map[string]any, len(props))
				for key := range props {
					var rule any = map[string]string{"$ref": "#/properties/" + key}
					if key == "features" {
						// The exact key still has the non-null properties rule.
						rule = map[string]any{"anyOf": []any{rule, map[string]string{"type": "null"}}}
					}
					aliases[configAliasPattern(key)] = rule
				}
				d["patternProperties"] = aliases
				// The rest of validate: frontend is optional (self-drawn apps).
				required = []string{"name", "id", "version"}
			}
			if len(required) > 0 {
				d["required"] = required
			}
			if doc := docs[name]; doc != "" {
				d["description"] = doc
			}
			defs[name] = d
		}
		return map[string]any{"$ref": "#/$defs/" + name}
	}
	typeSchema = func(rt reflect.Type, key string) map[string]any {
		if rt.Kind() == reflect.Pointer {
			rt = rt.Elem()
		}
		switch rt.Kind() {
		case reflect.String:
			s := map[string]any{"type": "string"}
			if e, ok := schemaEnums[key]; ok {
				s["enum"] = e
			}
			return s
		case reflect.Bool:
			return map[string]any{"type": "boolean"}
		case reflect.Int, reflect.Int64:
			return map[string]any{"type": "integer"}
		case reflect.Slice:
			s := map[string]any{"type": "array", "items": typeSchema(rt.Elem(), key+"[]")}
			if key == "Config.Permissions" {
				var names []string
				for _, p := range permissions {
					names = append(names, p.name)
				}
				slices.Sort(names)
				s["items"] = map[string]any{"type": "string", "enum": names}
			}
			if key == "Config.Features" {
				s["items"] = map[string]any{"type": "string", "enum": []string{"canvas", "webview"}}
				s["minItems"] = 1
			}
			return s
		case reflect.Map:
			values := typeSchema(rt.Elem(), key+"{}")
			s := map[string]any{"type": "object", "additionalProperties": values}
			if key == "Config.LocalizedNames" {
				s["propertyNames"] = map[string]string{"pattern": `^[A-Za-z]{1,8}(-[A-Za-z0-9]{1,8})*$`}
				values["minLength"] = 1
				values["allOf"] = []any{
					map[string]string{"pattern": `\S`},
					map[string]any{"not": map[string]string{"pattern": `[/\\\u0000-\u001F\u007F-\u009F\uFFFE\uFFFF]|\.\.`}},
				}
			}
			return s
		case reflect.Struct:
			return structRef(rt)
		}
		t.Fatalf("%s: no schema for %s", key, rt)
		return nil
	}
	structRef(reflect.TypeFor[Config]())
	cfg := defs["Config"].(map[string]any)
	delete(defs, "Config")
	out := map[string]any{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"$id":     SchemaURL,
		"title":   "tan.json",
	}
	for k, v := range cfg {
		out[k] = v
	}
	out["$defs"] = defs
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(b, '\n')
}

// fieldDocs maps "Type.Field" and "Type" to their comments in the
// package's non-test sources.
func fieldDocs(t *testing.T) map[string]string {
	t.Helper()
	fset := token.NewFileSet()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	docs := map[string]string{}
	clean := func(groups ...*ast.CommentGroup) string {
		for _, g := range groups {
			if g == nil {
				continue
			}
			// Prose only: indented lines are code examples.
			var prose []string
			for _, l := range strings.Split(g.Text(), "\n") {
				if !strings.HasPrefix(l, "\t") && !strings.HasPrefix(l, " ") {
					prose = append(prose, l)
				}
			}
			s := strings.Join(strings.Fields(strings.Join(prose, " ")), " ")
			if s != "" {
				return s
			}
		}
		return ""
	}
	for _, e := range entries {
		n := e.Name()
		if !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, n, nil, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.TYPE {
				continue
			}
			for _, sp := range g.Specs {
				ts := sp.(*ast.TypeSpec)
				st, ok := ts.Type.(*ast.StructType)
				if !ok || !ast.IsExported(ts.Name.Name) {
					continue
				}
				if s := clean(ts.Doc, g.Doc); s != "" && !strings.HasPrefix(s, "\"") {
					docs[ts.Name.Name] = s
				}
				for _, fl := range st.Fields.List {
					for _, id := range fl.Names {
						if s := clean(fl.Doc, fl.Comment); s != "" {
							docs[ts.Name.Name+"."+id.Name] = s
						}
					}
				}
			}
		}
	}
	return docs
}

func TestConfigSchemaReservesBuiltinAliases(t *testing.T) {
	var schema struct {
		Patterns map[string]struct {
			Ref string `json:"$ref"`
		} `json:"patternProperties"`
	}
	b, err := os.ReadFile("tan.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &schema); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"CGO": "#/properties/cgo", "Frontend": "#/properties/frontend", "cloud": ""} {
		var got []string
		for pat, rule := range schema.Patterns {
			if regexp.MustCompile(pat).MatchString(key) {
				got = append(got, rule.Ref)
			}
		}
		if want == "" && len(got) == 0 {
			continue
		}
		if len(got) != 1 || got[0] != want {
			t.Errorf("%q: got %v, want %q", key, got, want)
		}
	}
}

// configAliasPattern spells out Unicode simple folds without inline flags,
// which are not portable in JSON Schema's ECMA-262 regular expressions.
func configAliasPattern(name string) string {
	var b strings.Builder
	b.WriteByte('^')
	for _, r := range name {
		if next := unicode.SimpleFold(r); next != r {
			b.WriteByte('[')
			b.WriteRune(r)
			for f := next; f != r; f = unicode.SimpleFold(f) {
				b.WriteRune(f)
			}
			b.WriteByte(']')
		} else {
			b.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	b.WriteByte('$')
	return b.String()
}

func TestConfigSchemaFeaturesAliasNull(t *testing.T) {
	const prefix = `{"name":"App","id":"com.example.app","version":"1.0.0",`
	if _, err := ParseConfig([]byte(prefix + `"Features":null}`)); err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Patterns map[string]struct {
			AnyOf []struct {
				Type string `json:"type"`
				Ref  string `json:"$ref"`
			} `json:"anyOf"`
		} `json:"patternProperties"`
		Properties map[string]struct {
			Type string `json:"type"`
		} `json:"properties"`
	}
	b, err := os.ReadFile("tan.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &schema); err != nil {
		t.Fatal(err)
	}
	if schema.Properties["features"].Type != "array" {
		t.Fatal("canonical features must still require an array")
	}
	for pat, rule := range schema.Patterns {
		if !regexp.MustCompile(pat).MatchString("Features") {
			continue
		}
		if len(rule.AnyOf) == 2 && rule.AnyOf[0].Ref == "#/properties/features" && rule.AnyOf[1].Type == "null" {
			return
		}
	}
	t.Fatal("Features alias does not allow null alongside the array rule")
}
