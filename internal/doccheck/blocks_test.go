package doccheck

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestExtractGoBlocks(t *testing.T) {
	md := []byte("a\n<!-- snippet -->\n```go\nui.Text(c, \"hello\")\n```\n\n" +
		"```text\n```go\n```\n\n<!-- legacy -->\n```go\nui.State(c, 0)\n```\n" +
		"<!-- no-compile -->\n\n```go\npackage main\n```\n\n```go\nvar x int\n```\n")
	want := []Block{
		{Line: 3, Code: "ui.Text(c, \"hello\")\n", Mode: "snippet"},
		{Line: 12, Code: "ui.State(c, 0)\n", Mode: "legacy"},
		{Line: 17, Code: "package main\n", Mode: "no-compile"},
		{Line: 21, Code: "var x int\n"},
	}
	if got := ExtractGoBlocks(md); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v; want %#v", got, want)
	}
}

func TestBlockContext(t *testing.T) {
	md := []byte("<!-- go-imports: fmt -->\n<!-- go-context: 1 -->\n<!-- go-params: label string -->\n<!-- go-use: value -->\n<!-- snippet -->\n```go\nvalue := fmt.Sprint(label)\n```\n")
	imports, prior, params, used := blockContext(md, 6)
	if !reflect.DeepEqual(imports, []string{"fmt"}) || !reflect.DeepEqual(prior, []int{1}) || !reflect.DeepEqual(params, []string{"label string"}) || !reflect.DeepEqual(used, []string{"value"}) {
		t.Fatalf("imports %v, context %v, params %v, used %v", imports, prior, params, used)
	}
	code := blockSource("doc.md", Block{Line: 6, Mode: "snippet", Code: "value := fmt.Sprint(label)\n"}, imports, params, used)
	if !strings.Contains(code, `import "fmt"`) || !strings.Contains(code, `func _(c *ui.Context, label string)`) || !strings.Contains(code, `_ = value`) {
		t.Fatal(code)
	}
}

// noCompileAllowed records exact opening fence lines for examples that cannot
// be compiled on the host (for example, an intentionally broken old API).
var noCompileAllowed = map[string]string{
	"site/guide/packaging.md:83": "The shared executable entry imports the application's private example.com/notes/internal/app package, supplied by the user's project.",
}

// The examples embed project assets. The test only needs the files to exist
// to check the example's types and calls against the public API.
var embedFixtures = map[string][]string{
	"site/guide/concepts/assets.md": {"frontend/dist/index.html"},
	"site/guide/i18n.md":            {"locales/en.json"},
	"site/en/guide/i18n.md":         {"locales/en.json"},
	"site/guide/system/tray.md":     {"icon.png", "icon-mac.png"},
}

func TestDocGoBlocksCompile(t *testing.T) {
	root := rootDir(t)
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "go.mod"), fmt.Sprintf("module github.com/tangoui/tango/doccheck\n\ngo 1.27\n\nrequire github.com/tangoui/tango v0.0.0\nreplace github.com/tangoui/tango => %q\n", root))
	locations := map[string]string{}
	var packages []string
	count, legacyCount, noCompileCount := 0, 0, 0
	walkSources(t, func(path string, contents []byte) {
		if filepath.Ext(path) != ".md" {
			return
		}
		blocks := ExtractGoBlocks(contents)
		for blockIndex, block := range blocks {
			location := fmt.Sprintf("%s:%d", path, block.Line)
			switch block.Mode {
			case "legacy":
				legacyCount++
				if !legacyPage(path) {
					t.Errorf("%s\tlegacy marker outside migration guide", location)
				}
				continue
			case "no-compile":
				noCompileCount++
				if noCompileAllowed[location] == "" {
					t.Errorf("%s\tunregistered no-compile marker", location)
				}
				continue
			}
			count++
			name := fmt.Sprintf("block%04d", count)
			pkg := filepath.Join(dir, name)
			packages = append(packages, "./"+name)
			locations[name] = location
			if err := os.Mkdir(pkg, 0700); err != nil {
				t.Fatal(err)
			}
			imports, prior, params, used := blockContext(contents, block.Line)
			code := blockSource(path, block, imports, params, used)
			mustWrite(t, filepath.Join(pkg, "block.go"), code)
			if strings.Contains(block.Code, "//go:embed") {
				for _, name := range embedFixtures[path] {
					asset := filepath.Join(pkg, name)
					if err := os.MkdirAll(filepath.Dir(asset), 0700); err != nil {
						t.Fatal(err)
					}
					mustWrite(t, asset, "{}")
				}
			}
			// Each explicit context refers to an earlier Go block in the same
			// Markdown page. Compile its declarations in a sibling file.
			for _, index := range prior {
				if index < 1 || index > blockIndex {
					t.Errorf("%s\tinvalid context block %d", location, index)
					continue
				}
				contextBlock := blocks[index-1]
				if contextBlock.Mode != "" {
					t.Errorf("%s\tcontext block %d must contain ordinary declarations", location, index)
					continue
				}
				contextImports, _, _, _ := blockContext(contents, contextBlock.Line)
				mustWrite(t, filepath.Join(pkg, fmt.Sprintf("context%d.go", index)), blockSource(path, contextBlock, contextImports, nil, nil))
			}
		}
	})
	if count == 0 {
		t.Fatal("no Go blocks extracted")
	}
	t.Logf("compiling %d Go blocks (%d legacy, %d registered no-compile)", count, legacyCount, noCompileCount)
	// Resolve imports first so a single missing external package does not
	// prevent compilation of all the other blocks. Every failed package is
	// reported with its original document location.
	args := append([]string{"list", "-e", "-json", "-p", "1", "-mod=mod"}, packages...)
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("resolve document packages: %v", err)
	}
	type packageError struct{ Err string }
	decoder := json.NewDecoder(strings.NewReader(string(out)))
	var buildable []string
	for {
		var p struct {
			ImportPath string
			Error      *packageError
			DepsErrors []packageError
		}
		if err := decoder.Decode(&p); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		name := filepath.Base(p.ImportPath)
		location := locations[name]
		if location == "" {
			t.Fatalf("unexpected document package: %s", p.ImportPath)
		}
		if p.Error != nil {
			t.Errorf("%s\t%s", location, p.Error.Err)
		} else if len(p.DepsErrors) != 0 {
			for _, e := range p.DepsErrors {
				t.Errorf("%s\t%s", location, e.Err)
			}
		} else {
			buildable = append(buildable, "./"+name)
		}
		delete(locations, name)
	}
	if len(locations) != 0 {
		t.Fatalf("go list missed %d document packages", len(locations))
	}
	if len(buildable) != 0 {
		args = append([]string{"build", "-p", "1", "-mod=mod"}, buildable...)
		cmd = exec.Command("go", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("document Go blocks: %v\n%s", err, out)
		}
	}

}

func mustWrite(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
}

var packageLine = regexp.MustCompile(`(?m)^package[ \t]+\w+`)

// blockContext reads annotations immediately before a fence or its mode
// comment. go-imports lists omitted imports, go-context lists earlier Go
// block numbers (one-based), go-params supplies the snippet's omitted
// parameters, and go-use models values that are used by omitted code.
func blockContext(md []byte, line int) ([]string, []int, []string, []string) {
	lines := strings.Split(string(md), "\n")
	var imports []string
	var prior []int
	var params []string
	var used []string
	for i := line - 2; i >= 0; i-- {
		text := strings.TrimSpace(lines[i])
		switch {
		case text == "", text == "<!-- snippet -->":
			continue
		case strings.HasPrefix(text, "<!-- go-imports:") && strings.HasSuffix(text, "-->"):
			imports = append(imports, strings.Fields(strings.TrimSuffix(strings.TrimPrefix(text, "<!-- go-imports:"), "-->"))...)
		case strings.HasPrefix(text, "<!-- go-use:") && strings.HasSuffix(text, "-->"):
			used = append(used, strings.Fields(strings.TrimSuffix(strings.TrimPrefix(text, "<!-- go-use:"), "-->"))...)
		case strings.HasPrefix(text, "<!-- go-params:") && strings.HasSuffix(text, "-->"):
			params = append(params, strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(text, "<!-- go-params:"), "-->")))
		case strings.HasPrefix(text, "<!-- go-context:") && strings.HasSuffix(text, "-->"):
			for _, field := range strings.Fields(strings.TrimSuffix(strings.TrimPrefix(text, "<!-- go-context:"), "-->")) {
				index, err := strconv.Atoi(field)
				if err != nil {
					index = -1
				}
				prior = append(prior, index)
			}
		default:
			return imports, prior, params, used
		}
	}
	return imports, prior, params, used
}

func blockSource(path string, block Block, imports, params, used []string) string {
	// Use a library package so go build checks the complete code without
	// linking an executable for every example.
	prefix := fmt.Sprintf("//line %s:%d\n", path, block.Line+1)
	var declarations strings.Builder
	for _, name := range imports {
		fmt.Fprintf(&declarations, "import %q\n", name)
	}
	if block.Mode == "snippet" {
		parameters := strings.Join(append([]string{"c *ui.Context"}, params...), ", ")
		var epilogue strings.Builder
		for _, name := range used {
			fmt.Fprintf(&epilogue, "_ = %s\n", name)
		}
		return "package docblock\nimport \"github.com/tangoui/tango/ui\"\n" + declarations.String() + "func _(" + parameters + ") {\n" + prefix + block.Code + "\n" + epilogue.String() + "}\n"
	}
	var epilogue strings.Builder
	for _, name := range used {
		fmt.Fprintf(&epilogue, "\nvar _ = %s\n", name)
	}
	if loc := packageLine.FindStringIndex(block.Code); loc != nil {
		before := block.Code[:loc[0]]
		original := block.Code[loc[1]:]
		return before + "package docblock\n" + declarations.String() + fmt.Sprintf("//line %s:%d\n", path, block.Line+1+strings.Count(before, "\n")) + original + epilogue.String()
	}
	return "package docblock\n" + declarations.String() + prefix + block.Code + epilogue.String()
}

func TestGoFenceAtEOF(t *testing.T) {
	blocks := ExtractGoBlocks([]byte("```go\nvar x = undefined"))
	if len(blocks) != 1 || blocks[0].Code != "var x = undefined\n" {
		t.Fatalf("missing Go block at EOF: %v", blocks)
	}
}
