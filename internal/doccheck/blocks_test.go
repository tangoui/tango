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

// noCompileAllowed records exact opening fence lines for examples that cannot
// be compiled on the host (for example, an intentionally broken old API).
var noCompileAllowed = map[string]string{}

func TestDocGoBlocksCompile(t *testing.T) {
	checkEnabled(t)
	root := rootDir(t)
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "go.mod"), fmt.Sprintf("module github.com/tangoui/tango/doccheck\n\ngo 1.27\n\nrequire github.com/tangoui/tango v0.0.0\nreplace github.com/tangoui/tango => %q\n", root))
	locations := map[string]string{}
	var packages []string
	count := 0
	walkSources(t, func(path string, contents []byte) {
		if filepath.Ext(path) != ".md" {
			return
		}
		for _, block := range ExtractGoBlocks(contents) {
			location := fmt.Sprintf("%s:%d", path, block.Line)
			switch block.Mode {
			case "legacy":
				if !legacyPage(path) {
					t.Errorf("%s\tlegacy marker outside migration guide", location)
				}
				continue
			case "no-compile":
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
			code := blockSource(path, block)
			mustWrite(t, filepath.Join(pkg, "block.go"), code)
		}
	})
	if count == 0 {
		t.Fatal("no Go blocks extracted")
	}
	t.Logf("compiling %d Go blocks", count)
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

var packageLine = regexp.MustCompile(`(?m)^\s*package\s+\w+`)

func blockSource(path string, block Block) string {
	// Use a library package so go build checks the complete code without
	// linking an executable for every example.
	prefix := fmt.Sprintf("//line %s:%d\n", path, block.Line+1)
	if block.Mode == "snippet" {
		return "package docblock\nimport \"github.com/tangoui/tango/ui\"\nfunc _(c *ui.Context) {\n" + prefix + block.Code + "\n}\n"
	}
	if packageLine.MatchString(block.Code) {
		return prefix + packageLine.ReplaceAllString(block.Code, "package docblock")
	}
	return "package docblock\n" + prefix + block.Code
}
