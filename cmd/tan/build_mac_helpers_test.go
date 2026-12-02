package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestMacHelperAppIcon(t *testing.T) {
	app := filepath.Join(t.TempDir(), "Demo.app")
	cfg := &Config{Name: "Demo", ID: "dev.example.demo", Version: "1.2.3"}
	cfg.MacOS.HelperApps = []MacHelperApp{{Name: "daemon", DisplayName: "Demo"}}
	writeDevTestFile(t, filepath.Join(app, "Contents", "MacOS", cfg.Exe()), "binary", 0o755)
	writeDevTestFile(t, filepath.Join(app, "Contents", "Resources", "icon.icns"), "icon bytes", 0o644)
	if err := writeMacHelperApps(cfg, app, "icon", false); err != nil {
		t.Fatal(err)
	}
	contents := filepath.Join(app, "Contents", "Helpers", "daemon.app", "Contents")
	if data, err := os.ReadFile(filepath.Join(contents, "Resources", "icon.icns")); err != nil || string(data) != "icon bytes" {
		t.Fatalf("helper icon = %q, %v", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(contents, "Info.plist")); err != nil || !bytes.Contains(data, []byte("<key>CFBundleIconFile</key>\n\t<string>icon</string>")) {
		t.Fatalf("helper icon metadata = %q, %v", data, err)
	}
}

func TestAdhocSignMacAppWithHelpers(t *testing.T) {
	if runtime.GOOS != "darwin" || !lookTool("codesign") {
		t.Skip("requires macOS codesign")
	}
	app := filepath.Join(t.TempDir(), "Demo.app")
	cfg := &Config{Name: "Demo", ID: "dev.example.signed-demo", Version: "1.2.3"}
	cfg.MacOS.HelperApps = []MacHelperApp{{Name: "agent"}}
	exe := filepath.Join(app, "Contents", "MacOS", cfg.Exe())
	if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := copyFile("/usr/bin/true", exe, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeBundle(cfg, app); err != nil {
		t.Fatal(err)
	}
	if err := adhocSignMacApp(context.Background(), app); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("codesign", "--verify", "--deep", "--strict", app).CombinedOutput(); err != nil {
		t.Fatalf("verify app and helper: %v: %s", err, out)
	}
	for bundle, id := range map[string]string{
		app: cfg.ID,
		filepath.Join(app, "Contents", "Helpers", "agent.app"): cfg.ID + ".agent",
	} {
		out, err := exec.Command("codesign", "-d", "--verbose=2", bundle).CombinedOutput()
		if err != nil || !bytes.Contains(out, []byte("Identifier="+id+"\n")) {
			t.Fatalf("%s signature = %s, %v, want %s", bundle, out, err, id)
		}
	}
}

func TestMacHelperAppsConfig(t *testing.T) {
	for _, tc := range []struct {
		name, helpers string
		invalid       bool
	}{
		{"omitted", "", false},
		{"two helpers", `,"macos":{"helperApps":[{"name":"daemon"},{"name":"indexer","id":"dev.example.indexer"}]}`, false},
		{"duplicate names", `,"macos":{"helperApps":[{"name":"daemon"},{"name":"Daemon"}]}`, true},
		{"traversal", `,"macos":{"helperApps":[{"name":"../daemon"}]}`, true},
		{"invalid id", `,"macos":{"helperApps":[{"name":"daemon","id":"bad"}]}`, true},
		{"main id", `,"macos":{"helperApps":[{"name":"daemon","id":"dev.example.Demo"}]}`, true},
		{"default id collision", `,"macos":{"helperApps":[{"name":"daemon","id":"dev.example.demo.indexer"},{"name":"Indexer"}]}`, true},
		{"blank display name", `,"macos":{"helperApps":[{"name":"daemon","displayName":"  "}]}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseConfig([]byte(`{"name":"Demo","id":"dev.example.demo","version":"1.2.3"` + tc.helpers + `}`))
			if !tc.invalid && err != nil || tc.invalid && (err == nil || !strings.Contains(err.Error(), "macos.helperApps")) {
				t.Fatalf("ParseConfig error = %v, invalid = %v", err, tc.invalid)
			}
		})
	}
}

func TestBuildMacHelperApps(t *testing.T) {
	cfg, err := ParseConfig([]byte(`{
		"name":"Demo","id":"dev.example.demo","version":"1.2.3","urlSchemes":["demo"],
		"macos":{"minVersion":"13.0","helperApps":[{"name":"Daemon"},{"name":"indexer","id":"dev.example.indexer","displayName":"Search & Index"}]}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(t.TempDir(), "Demo.app")
	exe := filepath.Join(app, "Contents", "MacOS", cfg.Exe())
	writeDevTestFile(t, exe, "main executable bytes", 0o755)
	writeDevTestFile(t, filepath.Join(app, "Contents", "Helpers", "Daemon"), "raw CLI helper", 0o755)
	if err := writeBundle(cfg, app); err != nil {
		t.Fatal(err)
	}
	main, err := os.Stat(exe)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, id, display string }{
		{"Daemon", "dev.example.demo.daemon", "Demo (Daemon)"},
		{"indexer", "dev.example.indexer", "Search &amp; Index"},
	} {
		contents := filepath.Join(app, "Contents", "Helpers", tc.name+".app", "Contents")
		helper := filepath.Join(contents, "MacOS", tc.name)
		data, err := os.ReadFile(helper)
		if err != nil || string(data) != "main executable bytes" {
			t.Fatalf("helper executable = %q, %v", data, err)
		}
		st, err := os.Stat(helper)
		if err != nil || os.SameFile(main, st) {
			t.Fatalf("helper has no independent executable: %v", err)
		}
		if runtime.GOOS != "windows" && st.Mode().Perm()&0o111 == 0 {
			t.Fatalf("helper is not executable: %s", st.Mode())
		}
		info, err := os.ReadFile(filepath.Join(contents, "Info.plist"))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range []string{
			"<key>LSUIElement</key>\n\t<true/>",
			"<key>CFBundleExecutable</key>\n\t<string>" + tc.name + "</string>",
			"<key>CFBundleIdentifier</key>\n\t<string>" + tc.id + "</string>",
			"<key>CFBundleDisplayName</key>\n\t<string>" + tc.display + "</string>",
			"<key>CFBundleVersion</key>\n\t<string>1.2.3</string>",
			"<key>CFBundleShortVersionString</key>\n\t<string>1.2.3</string>",
			"<key>LSMinimumSystemVersion</key>\n\t<string>13.0</string>",
		} {
			if !bytes.Contains(info, []byte(entry)) {
				t.Errorf("%s lacks %s", tc.name, entry)
			}
		}
		if bytes.Contains(info, []byte("CFBundleURLTypes")) || bytes.Contains(info, []byte("CFBundleIconFile")) {
			t.Errorf("unexpected registration or icon in %s", info)
		}
		lintPlist(t, tc.name, info)
	}
	mainInfo, err := os.ReadFile(filepath.Join(app, "Contents", "Info.plist"))
	if err != nil || !bytes.Contains(mainInfo, []byte("CFBundleURLTypes")) || bytes.Contains(mainInfo, []byte("LSUIElement")) {
		t.Fatalf("main plist = %s, %v", mainInfo, err)
	}
	raw, err := os.ReadFile(filepath.Join(app, "Contents", "Helpers", "Daemon"))
	if err != nil || string(raw) != "raw CLI helper" {
		t.Fatalf("raw CLI helper = %q, %v", raw, err)
	}
}
