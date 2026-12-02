package main

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestMacSharedExecutableConfig(t *testing.T) {
	for _, tc := range []struct {
		pkg     string
		invalid bool
	}{
		{"./internal/entry", false},
		{" ./internal/entry", true},
		{"./internal/../../entry", true},
		{"/tmp/entry", true},
		{"example.com/entry", true},
	} {
		t.Run(tc.pkg, func(t *testing.T) {
			_, err := ParseConfig([]byte(`{"name":"Demo","id":"dev.example.demo","version":"1.0.0",
				"macos":{"sharedExecutablePackage":"` + tc.pkg + `","helperApps":[{"name":"worker"}]}}`))
			if tc.invalid && (err == nil || !strings.Contains(err.Error(), "macos.sharedExecutablePackage")) ||
				!tc.invalid && err != nil {
				t.Fatalf("ParseConfig error = %v, invalid = %v", err, tc.invalid)
			}
		})
	}
}

func TestBuildMacSharedExecutable(t *testing.T) {
	if runtime.GOOS != "darwin" || exec.Command("xcrun", "--find", "clang").Run() != nil {
		t.Skip("requires macOS with Xcode command line tools")
	}
	t.Setenv("GOWORK", "off")
	project := t.TempDir()
	writeDevTestFile(t, filepath.Join(project, ConfigFile), `{"name":"Demo","id":"dev.example.shared","version":"1.0.0",
		"macos":{"sharedExecutablePackage":"./entry","helperApps":[{"name":"worker"}]}}`, 0o644)
	writeDevTestFile(t, filepath.Join(project, "go.mod"), "module example.com/shared\n\ngo 1.27\n", 0o644)
	writeDevTestFile(t, filepath.Join(project, "entry", "main.go"), `package main

import "C"
import ("fmt"; "os"; "unsafe")

//export TangoMain
func TangoMain(argc C.int, argv **C.char) {
	exe, err := os.Executable()
	if err != nil { panic(err) }
	args := unsafe.Slice(argv, int(argc))
	fmt.Printf("%s|%s|%s\n", exe, C.GoString(args[1]), C.GoString(args[2]))
	os.Exit(7)
}

func main() {}
`, 0o644)
	cfg, err := LoadConfig(project)
	if err != nil {
		t.Fatal(err)
	}
	a, err := buildTarget(t.Context(), cfg, hostTarget, filepath.Join(project, "out"), false, featureAll)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("codesign", "--verify", "--deep", "--strict", a.path).CombinedOutput(); err != nil {
		t.Fatalf("verify app: %v: %s", err, out)
	}
	helper := filepath.Join(a.path, "Contents", "Helpers", "worker.app")
	for _, tc := range []struct{ bundle, exe, id string }{
		{a.path, a.exe, cfg.ID},
		{helper, filepath.Join(helper, "Contents", "MacOS", "worker"), cfg.ID + ".worker"},
	} {
		out, err := exec.Command("codesign", "-dv", tc.bundle).CombinedOutput()
		if err != nil || !bytes.Contains(out, []byte("Identifier="+tc.id+"\n")) {
			t.Fatalf("%s signature = %s, %v", tc.bundle, out, err)
		}
		want, err := filepath.EvalSymlinks(tc.exe)
		if err != nil {
			t.Fatal(err)
		}
		out, err = exec.Command(tc.exe, "hello world", "--flag").CombinedOutput()
		path, args, _ := strings.Cut(strings.TrimSpace(string(out)), "|")
		got, pathErr := filepath.EvalSymlinks(path)
		if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 7 ||
			pathErr != nil || got != want || args != "hello world|--flag" {
			t.Fatalf("%s: output = %q, error = %v", tc.exe, out, err)
		}
	}
}
