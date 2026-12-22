package main

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

func TestCreateReleasedProjectVersions(t *testing.T) {
	const tangoModule = "github.com/tangoui/tango"
	versionIn := func(path string) string {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		mod, err := modfile.Parse(path, b, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, req := range mod.Require {
			if req.Mod.Path == tangoModule {
				return req.Mod.Version
			}
		}
		t.Fatalf("%s has no requirement for %s", path, tangoModule)
		return ""
	}

	embedded := versionIn("go.mod")
	for _, tc := range []struct {
		name, buildVersion, wantGoVersion string
	}{
		{"module", "", embedded},
		{"release binary", "0.99.1", "v0.99.1"},
		{"prerelease binary", "0.99.1-rc.1", "v0.99.1-rc.1"},
		{"pseudo-version is not a release tag", "0.99.1-0.20260102150405-abcdef123456", embedded},
		{"noncanonical version is not a release tag", "0.99", embedded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := version
			t.Cleanup(func() { version = old })
			version = tc.buildVersion

			dir := filepath.Join(t.TempDir(), "demo")
			if err := createProject(initOptions{Dir: dir, Template: "vue-ts"}); err != nil {
				t.Fatal(err)
			}
			if got := versionIn(filepath.Join(dir, "go.mod")); got != tc.wantGoVersion {
				t.Errorf("generated Tango dependency = %q, want %q", got, tc.wantGoVersion)
			}
			b, err := os.ReadFile(filepath.Join(dir, "frontend", "package.json"))
			if err != nil {
				t.Fatal(err)
			}
			var pkg struct{ Dependencies map[string]string }
			if err := json.Unmarshal(b, &pkg); err != nil {
				t.Fatal(err)
			}
			release := tc.wantGoVersion
			if module.IsPseudoVersion(release) {
				release, err = module.PseudoVersionBase(release)
				if err != nil {
					t.Fatal(err)
				}
			}
			if got, want := pkg.Dependencies["@tangoui/runtime"], strings.TrimPrefix(release, "v"); got != want {
				t.Errorf("generated runtime dependency = %q, want %q", got, want)
			}
		})
	}
}

// repoRoot is the Tango checkout this CLI lives in.
func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Skip("not inside a Tango checkout")
	}
	return root
}

func TestCreateProjectFiles(t *testing.T) {
	root := repoRoot(t)
	for _, ft := range frontendTemplates {
		t.Run(ft.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "Hello World")
			err := createProject(initOptions{Dir: dir, Template: ft.name, Local: root})
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := LoadConfig(dir)
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Name != "Hello World" || cfg.ID != "com.example.helloworld" || cfg.Frontend != ft.frontend {
				t.Errorf("config = %+v", cfg)
			}
			main, _ := os.ReadFile(filepath.Join(dir, "main.go"))
			if strings.Contains(string(main), "[[") {
				t.Errorf("main.go not rendered:\n%s", main)
			}
			if !cfg.HasFrontend() { // self-drawn UI: nothing to embed or build
				if _, err := os.Stat(filepath.Join(dir, "frontend")); err == nil {
					t.Error("frontend directory in a template without a front end")
				}
				return
			}
			embed := "//go:embed all:" + filepath.ToSlash(filepath.Join(cfg.Frontend.Dir, cfg.Frontend.Dist))
			if !strings.Contains(string(main), embed) || strings.Contains(string(main), "[[") {
				t.Errorf("main.go not rendered (want %q):\n%s", embed, main)
			}
			if _, err := os.Stat(cfg.DistDir()); err != nil {
				t.Errorf("embed dir missing: %v", err)
			}
			if pj, err := os.ReadFile(filepath.Join(dir, "frontend", "package.json")); err == nil {
				if !strings.Contains(string(pj), `"@tangoui/runtime": "file:`) || !strings.Contains(string(pj), `"hello-world-frontend"`) {
					t.Errorf("package.json:\n%s", pj)
				}
			} else if ft.name != "vanilla" {
				t.Error(err)
			}
			gi, _ := os.ReadFile(filepath.Join(dir, ".gitignore"))
			if ft.name == "vanilla" && strings.Contains(string(gi), "frontend") {
				t.Errorf("vanilla .gitignore hides the sources:\n%s", gi)
			}
			img, err := os.ReadFile(filepath.Join(dir, "icon.png"))
			if err != nil {
				t.Fatal(err)
			}
			if c, err := png.DecodeConfig(bytes.NewReader(img)); err != nil || c.Width != 1024 || c.Height != 1024 {
				t.Errorf("icon: %v %+v", err, c)
			}
		})
	}
}

func TestCreateProjectRejects(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "x"), nil, 0o644)
	if err := createProject(initOptions{Dir: dir, Template: "vanilla"}); err == nil {
		t.Error("non-empty dir accepted")
	}
	if err := createProject(initOptions{Dir: filepath.Join(dir, "new"), Template: "svelte"}); err == nil {
		t.Error("unknown template accepted")
	}
}

// TestGeneratedProjectBuilds compiles fresh projects against this checkout,
// offline (GOPROXY=off; the module cache must hold Tango's dependencies).
func TestGeneratedProjectBuilds(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles the generated projects")
	}
	root := repoRoot(t)
	for _, name := range []string{"vanilla", "vanilla-ts", "shadcn", "ui", "hybrid"} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "demo")
			if err := createProject(initOptions{Dir: dir, Template: name, Local: root}); err != nil {
				t.Fatal(err)
			}
			build := func(dev bool) string {
				bin := filepath.Join(t.TempDir(), "app")
				cmd := exec.Command("go", "build", "-p", "1", "-tags", buildTags(dev), "-o", bin, "./...")
				cmd.Dir = dir
				cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOPROXY=off", "GOWORK=off", "CGO_ENABLED=0")
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("go build: %v\n%s", err, out)
				}
				return bin
			}
			// tan dev (-tags tango_dev) hot-reloads the self-drawn
			// template; the hybrid one attaches a canvas to a WebView and
			// needs restarts.
			bin := build(true)
			if got, want := hotCapable(bin), name == "ui"; got != want {
				t.Errorf("hot reload %v, want %v (devhost %v, Attach %v)", got, want, hasDevHost(bin), usesAttach(bin))
			}
			// A production build (tan build, plain go build) has none of
			// the development features.
			if name == "ui" || name == "vanilla" {
				prod := build(false)
				if hasDevHost(prod) {
					t.Error("production build links the dev host")
				}
				if b, _ := os.ReadFile(prod); bytes.Contains(b, []byte("TANGO_DEV_URL")) || bytes.Contains(b, []byte("TANGO_AUTOMATION_TOKEN_FILE")) {
					t.Error("production build reads TANGO_DEV_URL or TANGO_AUTOMATION")
				}
			}
		})
	}
}

func TestCreateProjectInstallsSkill(t *testing.T) {
	t.Setenv("GOWORK", "off")
	root := repoRoot(t)
	for _, template := range []string{"ui", "vue-ts"} {
		t.Run(template, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "demo")
			if err := createProject(initOptions{Dir: dir, Template: template, Local: root}); err != nil {
				t.Fatal(err)
			}
			// A Windows checkout may have CRLF line endings.
			skill := strings.ReplaceAll(readSkillFixture(t, filepath.Join(dir, ".agents/skills/tango/SKILL.md")), "\r\n", "\n")
			if !strings.Contains(skill, "  tango-version: local\n") {
				t.Fatalf("missing local version in %q", skill)
			}
		})
	}
}

func TestCreateProjectSkillFailureIsWarning(t *testing.T) {
	t.Setenv("GOWORK", "off")
	t.Setenv("GOMODCACHE", t.TempDir())
	t.Setenv("GOPROXY", "off")
	dir := filepath.Join(t.TempDir(), "demo")
	out := captureStd(t, func() {
		if err := createProject(initOptions{Dir: dir, Template: "ui"}); err != nil {
			t.Errorf("createProject: %v", err)
		}
	})
	if !strings.Contains(out, "could not install the Tango AI skill") || !strings.Contains(out, "tan skills update") {
		t.Fatalf("missing recovery advice in %q", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "main.go")); err != nil {
		t.Fatal(err)
	}
}

func TestPrepareLocalRuntimeBuildsMissingDist(t *testing.T) {
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("npm is required for a local front end")
	}
	runtime := filepath.Join(t.TempDir(), "runtime-js")
	writeSkillFixture(t, filepath.Join(runtime, "package.json"), `{"name":"fixture-runtime","scripts":{"build":"node build.mjs"}}`)
	writeSkillFixture(t, filepath.Join(runtime, "package-lock.json"), `{"name":"fixture-runtime","lockfileVersion":3,"packages":{"":{"name":"fixture-runtime"}}}`)
	writeSkillFixture(t, filepath.Join(runtime, "tsconfig.json"), "{}")
	writeSkillFixture(t, filepath.Join(runtime, "src", "index.ts"), "export {}")
	writeSkillFixture(t, filepath.Join(runtime, "runtimejs", "tango.iife.js"), "checked-in copy")
	writeSkillFixture(t, filepath.Join(runtime, "build.mjs"), `
import { mkdirSync, writeFileSync } from "node:fs";
mkdirSync("dist");
for (const name of ["index.js", "index.d.ts", "tango.iife.js"]) {
  writeFileSync("dist/" + name, name);
}
writeFileSync("runtimejs/tango.iife.js", "generated copy");
`)
	if err := prepareLocalRuntime(t.Context(), runtime); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"index.js", "index.d.ts", "tango.iife.js"} {
		if got := readSkillFixture(t, filepath.Join(runtime, "dist", name)); got != name {
			t.Fatalf("dist/%s = %q", name, got)
		}
	}
	if got := readSkillFixture(t, filepath.Join(runtime, "runtimejs", "tango.iife.js")); got != "checked-in copy" {
		t.Fatalf("checkout's Go embed changed: %q", got)
	}
	if _, err := os.Stat(filepath.Join(runtime, "node_modules")); !os.IsNotExist(err) {
		t.Fatalf("checkout node_modules: %v, want it absent", err)
	}
	// A later init can reuse the build even if npm is now unavailable.
	t.Setenv("PATH", t.TempDir())
	if err := prepareLocalRuntime(t.Context(), runtime); err != nil {
		t.Fatal(err)
	}
	// A source changed after the build (a pull) makes it stale.
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(runtime, "src", "index.ts"), later, later); err != nil {
		t.Fatal(err)
	}
	if localRuntimeCurrent(runtime) {
		t.Fatal("dist older than src is current")
	}
}

func TestGoModLocalPathWithSpaces(t *testing.T) {
	local := filepath.Join(t.TempDir(), "my tango")
	f, err := modfile.Parse("go.mod", goMod("example.com/app", "v0.3.0", local), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Replace) != 1 || f.Replace[0].New.Path != filepath.ToSlash(local) {
		t.Fatalf("replace = %+v, want %s", f.Replace, filepath.ToSlash(local))
	}
}

func TestViteTemplatesPinLoopbackHost(t *testing.T) {
	for _, template := range frontendTemplates {
		if template.frontend.Dev == "" {
			continue
		}
		t.Run(template.name, func(t *testing.T) {
			config, err := templates.ReadFile("templates/" + template.name + "/frontend/vite.config.ts")
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(config), `host: "127.0.0.1"`) ||
				!strings.Contains(string(config), "strictPort: true") {
				t.Fatalf("Vite must report a conflict on the same IPv4 endpoint tan dev uses:\n%s", config)
			}
		})
	}
}
