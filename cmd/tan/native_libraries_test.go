package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeWindowsFiles(t *testing.T) {
	root := t.TempDir()
	cfg, err := ParseConfig([]byte(`{
		"name":"VideoPlayer", "id":"example.video", "version":"1.0.0",
		"nativeLibraries":[
			{"target":"windows/amd64","path":"libmpv-2.dll","licenses":["COPYING.txt"]},
			{"target":"windows/arm64","path":"arm64/libmpv-2.dll","licenses":["MISSING.txt"]}
		]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	cfg.dir = root
	for _, file := range []string{"libmpv-2.dll", "COPYING.txt"} {
		if err := os.WriteFile(filepath.Join(root, file), []byte(file), 0644); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	a := artifact{target: target{"windows", "amd64"}, dir: dir, exe: filepath.Join(dir, "VideoPlayer.exe")}
	if err := bundleNativeLibraries(t.Context(), cfg, &a); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"libmpv-2.dll", "licenses/COPYING.txt"} {
		b, err := os.ReadFile(filepath.Join(dir, rel))
		if err != nil || string(b) != filepath.Base(rel) {
			t.Fatalf("%s: %q %v", rel, b, err)
		}
	}
	nsi, err := renderNSIS(cfg, newNSISVars(cfg, a, filepath.Join(dir, "setup.exe"), nsisAssets{}))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`Delete /REBOOTOK "$INSTDIR\libmpv-2.dll"`, `SetOutPath "$INSTDIR\licenses"`, `Delete "$INSTDIR\licenses\COPYING.txt"`} {
		if !strings.Contains(string(nsi), want) {
			t.Errorf("installer missing %s", want)
		}
	}
	if err := os.WriteFile(a.exe, []byte("test executable"), 0755); err != nil {
		t.Fatal(err)
	}
	cfg.Windows.Publisher = "CN=VideoPlayer"
	layout := filepath.Join(t.TempDir(), "layout")
	if err := writeMSIXLayout(cfg, a, layout); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"libmpv-2.dll", "licenses/COPYING.txt"} {
		if _, err := os.Stat(filepath.Join(layout, rel)); err != nil {
			t.Fatal(err)
		}
	}
	if tool, err := exec.LookPath("makensis"); err == nil {
		setup := filepath.Join(dir, "setup.exe")
		script, err := writeNSISScript(cfg, a, setup)
		if err != nil {
			t.Fatal(err)
		}
		if out, err := exec.CommandContext(t.Context(), tool, "-V2", script).CombinedOutput(); err != nil {
			t.Fatalf("makensis: %v\n%s", err, out)
		}
		if info, err := os.Stat(setup); err != nil || info.Size() == 0 {
			t.Fatalf("missing installer: %v", err)
		}
	}

}

func TestNativeLibraryRejectsDuplicateDestination(t *testing.T) {
	cfg, err := ParseConfig([]byte(`{
		"name":"VideoPlayer", "id":"example.video", "version":"1.0.0",
		"nativeLibraries":[
			{"target":"windows","path":"one/foo.dll"},
			{"target":"windows/amd64","path":"two/FOO.dll"}
		]
	}`))
	if err == nil {
		a := artifact{target: target{"windows", "amd64"}, dir: t.TempDir()}
		err = bundleNativeLibraries(context.Background(), cfg, &a)
	}
	if err == nil || !strings.Contains(err.Error(), "destination") {
		t.Fatalf("duplicate destination = %v", err)
	}
}
