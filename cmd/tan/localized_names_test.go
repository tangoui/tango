package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

const localizedConfigStart = `{"name":"Yingxia","id":"com.example.yingxia","version":"1.0.0"`

func localizedConfig(t *testing.T, fields string) *Config {
	t.Helper()
	cfg, err := ParseConfig([]byte(localizedConfigStart + fields + `}`))
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestLocalizedNamesConfig(t *testing.T) {
	for _, object := range []string{
		`{"en":"One","EN":"Two"}`, `{"ja":"One","ja":"Two"}`,
		`{"ja":" "}`, `{"ja":null}`, `null`, `{"ja":"bad\u007f"}`, `{"ja":"bad\uFFFE"}`, `{"ja":"bad\uFFFF"}`,
		`{"ja":"bad/name"}`, `{"ja":"bad\\name"}`, `{"ja":"bad..name"}`,
		`{"":"Empty"}`, `{"pt_BR":"Underscore"}`, `{"en-x":"Private"}`, `{"../ja":"Path"}`,
		`{"sl-rozaj-rozaj":"Duplicate variant"}`, `{"en-t-ja-t-fr":"Duplicate extension"}`,
	} {
		if _, err := ParseConfig([]byte(localizedConfigStart + `,"localizedNames":` + object + `}`)); err == nil || !strings.Contains(err.Error(), "localizedNames") {
			t.Errorf("localizedNames %s: %v", object, err)
		}
	}
	cfg := localizedConfig(t, `,"localizedNames":{"ZH-hans":"影匣","pt-br":"Caixa","ja":"影箱","x-test":"Private"},"localizations":["en","zh-Hans","ZH-hans"]`)
	if got, want := cfg.AppleLocalizations(), []string{"en", "zh-Hans", "ja", "pt-BR", "x-test"}; !reflect.DeepEqual(got, want) {
		t.Errorf("AppleLocalizations = %v, want %v", got, want)
	}
	if cfg.Exe() != "Yingxia" || !strings.Contains(string(cfg.Marshal()), `"pt-BR": "Caixa"`) {
		t.Errorf("marshaled config = %s", cfg.Marshal())
	}
}

func TestLocalizedAppleNames(t *testing.T) {
	cfg := localizedConfig(t, `,"localizedNames":{"zh-Hans":"影匣 & Co","ja":"エイキョウ"},"macos":{"helperApps":[{"name":"agent"},{"name":"daemon","displayName":"Explicit"}]}`)
	app := filepath.Join(t.TempDir(), "Yingxia.app")
	writeDevTestFile(t, filepath.Join(app, "Contents", "MacOS", cfg.Exe()), "exe", 0o755)
	if err := writeBundle(cfg, app); err != nil {
		t.Fatal(err)
	}
	res := filepath.Join(app, "Contents", "Resources")
	check := func(res, locale, want string) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(res, locale+".lproj", "InfoPlist.strings"))
		if err != nil || !utf8.Valid(b) || !strings.HasPrefix(string(b), `<?xml version="1.0" encoding="UTF-8"?>`) {
			t.Fatalf("InfoPlist.strings = %q, %v", b, err)
		}
		for _, key := range []string{"CFBundleName", "CFBundleDisplayName"} {
			if !strings.Contains(string(b), "<key>"+key+"</key>\n\t<string>"+want+"</string>") {
				t.Errorf("%s missing %s = %s: %s", res, key, want, b)
			}
		}
	}
	check(res, "zh-Hans", "影匣 &amp; Co")
	check(res, "ja", "エイキョウ")
	check(res, "en", "Yingxia")
	helper := filepath.Join(app, "Contents", "Helpers")
	check(filepath.Join(helper, "agent.app", "Contents", "Resources"), "ja", "エイキョウ (agent)")
	if _, err := os.Stat(filepath.Join(helper, "daemon.app", "Contents", "Resources", "ja.lproj")); !os.IsNotExist(err) {
		t.Errorf("explicit helper localization: %v", err)
	}

	ime := localizedConfig(t, `,"localizedNames":{"en-US":"English IME","ja":"日本語"}`)
	ime.ID = "com.example.inputmethod.demo"
	ime.InputMethod = &InputMethod{Modes: []InputMode{{ID: "demo", Label: "Mode label", Short: "M"}}}
	imeRes := t.TempDir()
	if err := writeInputMethodResources(ime, imeRes); err != nil {
		t.Fatal(err)
	}
	check(imeRes, "ja", "日本語")
	check(imeRes, "en", "Yingxia")
	b, err := os.ReadFile(filepath.Join(imeRes, "ja.lproj", "InfoPlist.strings"))
	if err != nil || !strings.Contains(string(b), "<key>com.example.inputmethod.demo.demo</key>\n\t<string>Mode label</string>") {
		t.Errorf("IME mode label missing: %s, %v", b, err)
	}

	english := localizedConfig(t, `,"localizedNames":{"en":"English name","ja":"日本語"}`)
	ios := t.TempDir()
	if err := writeAppleLocalizedNames(ios, english.LocalizedNames, english.Name, "", nil); err != nil {
		t.Fatal(err)
	}
	check(ios, "und", "Yingxia")
	check(ios, "en", "English name")
	if info := iosInfoPlist(english, iosSDK{}, nil); info.get("CFBundleDevelopmentRegion") != "und" {
		t.Errorf("iOS fallback region: %v", info.get("CFBundleDevelopmentRegion"))
	}
}

func TestLocalizedLinuxNames(t *testing.T) {
	cfg := localizedConfig(t, `,"localizedNames":{"ja":"エイキョウ","zh-Hant":"影匣","zh-Hans":"影匣","pt-BR":"Caixa","sr-Latn-RS":"Latin","fr-CA":"  Nom  ","de-1901":"Variant"}`)
	for _, desktop := range []string{desktopEntry(cfg), string(flatpakTree(cfg, nil)["share/applications/"+cfg.ID+".desktop"])} {
		for _, want := range []string{"Name=Yingxia", "Name[ja]=エイキョウ", "Name[zh_TW]=影匣", "Name[zh_CN]=影匣", "Name[pt_BR]=Caixa", "Name[sr_RS@latin]=Latin", `Name[fr_CA]=\s\sNom\s\s`} {
			if !strings.Contains(desktop, want+"\n") {
				t.Errorf("desktop entry lacks %q:\n%s", want, desktop)
			}
		}
		if strings.Contains(desktop, "Variant") {
			t.Error("a variant-only name was emitted as a general German name")
		}
	}
}

func TestLocalizedXcodeNames(t *testing.T) {
	cfg := localizedConfig(t, `,"localizedNames":{"en":"English name","pt-BR":"Caixa","ja":"日本語"}`)
	project := pbxproj(cfg, xcodeInputs{})
	for _, want := range []string{"developmentRegion = und;", "isa = PBXVariantGroup;", "path = ja.lproj/InfoPlist.strings;", `path = "pt-BR.lproj/InfoPlist.strings";`, "InfoPlist.strings in Resources */,"} {
		if !strings.Contains(project, want) {
			t.Errorf("Xcode project lacks %q", want)
		}
	}
}

func TestLocalizedNSISNames(t *testing.T) {
	cfg := localizedConfig(t, `,"localizedNames":{"zh-CN":"影匣","ja":"エイキョウ","fr":"Nom $ Pro","pt-BR":"CON"},"localizations":["ja","zh-Hans","de"],"installer":{"windows":{"desktopShortcut":"always"}}`)
	script := nsisScript(cfg, artifact{target: target{"windows", "amd64"}, exe: "Yingxia.exe"}, "setup.exe")
	for _, want := range []string{
		`!insertmacro MUI_LANGUAGE "French"`,
		`LangString TanDisplayName ${LANG_SIMPCHINESE} "影匣"`,
		`LangString TanDisplayName ${LANG_JAPANESE} "エイキョウ"`,
		`LangString TanDisplayName ${LANG_FRENCH} "Nom $$ Pro"`,
		`LangString TanDisplayName ${LANG_GERMAN} "Yingxia"`,
		`LangString TanShortcutName ${LANG_PORTUGUESEBR} "Yingxia"`,
		`WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\com.example.yingxia" "DisplayName" "$TanDisplayName"`,
		`ReadRegStr $TanShortcutName HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\com.example.yingxia" "ShortcutName"`,
		`CreateShortcut "$SMPROGRAMS\$TanShortcutName\$TanShortcutName.lnk"`,
		`CreateShortcut "$DESKTOP\$TanShortcutName.lnk"`,
		`Delete "$SMPROGRAMS\$TanShortcutName\$TanShortcutName.lnk"`,
		`Delete "$DESKTOP\$TanShortcutName.lnk"`,
		`IntCmp $0 ${LANG_PORTUGUESEBR} tan_shortcut_create tan_shortcut_default tan_shortcut_default`,
	} {
		if !strings.Contains(script, want) {
			t.Errorf("NSIS script lacks %q", want)
		}
	}
	cfg.Installer.Windows.DesktopShortcut = "ask"
	upgrade := nsisScript(cfg, artifact{target: target{"windows", "amd64"}, exe: "Yingxia.exe"}, "setup.exe")
	for _, want := range []string{`IfFileExists "$DESKTOP\$TanShortcutName.lnk" 0 +2`, `StrCmp $TanKeepDesktopShortcut "1" 0 +2` + "\n  Call TanDesktopShortcut"} {
		if !strings.Contains(upgrade, want) {
			t.Errorf("NSIS upgrade lacks %q", want)
		}
	}
}

func TestLocalizedMSIXNames(t *testing.T) {
	cfg := localizedConfig(t, `,"localizedNames":{"ja":"影匣 & Co","zh-Hans":"影匣"},"windows":{"publisher":"CN=Example"}`)
	fallback := string(appxManifest(cfg, "amd64"))
	if !strings.Contains(fallback, "<DisplayName>Yingxia</DisplayName>") || strings.Contains(fallback, "ms-resource:") {
		t.Errorf("MSIX fallback manifest = %s", fallback)
	}
	manifest := string(appxManifest(cfg, "amd64", "ja", "zh-Hans"))
	for _, want := range []string{`<DisplayName>ms-resource:AppName</DisplayName>`, `DisplayName="ms-resource:AppName"`, `<Resource Language="en-us"/>`, `<Resource Language="ja"/>`, `<Resource Language="zh-Hans"/>`} {
		if !strings.Contains(manifest, want) {
			t.Errorf("MSIX manifest lacks %q: %s", want, manifest)
		}
	}
	dir := t.TempDir()
	if err := writeMSIXNameResources(cfg, dir); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ path, name string }{
		{"Resources.resw", "Yingxia"}, {"lang-und/Resources.resw", "Yingxia"}, {"lang-ja/Resources.resw", "影匣 &amp; Co"},
		{"lang-zh-Hans/Resources.resw", "影匣"},
	} {
		b, err := os.ReadFile(filepath.Join(dir, tc.path))
		if err != nil || !strings.Contains(string(b), "<value>"+tc.name+"</value>") {
			t.Errorf("%s: %s, %v", tc.path, b, err)
		}
	}
}

func TestPackagingWithoutLocalizedNames(t *testing.T) {
	cfg := localizedConfig(t, `,"windows":{"publisher":"CN=Example"},"macos":{"helperApps":[{"name":"agent"}]}`)
	a := artifact{target: target{"windows", "amd64"}, exe: "Yingxia.exe"}
	app := filepath.Join(t.TempDir(), "Yingxia.app")
	writeDevTestFile(t, filepath.Join(app, "Contents", "MacOS", cfg.Exe()), "exe", 0o755)
	if err := writeBundle(cfg, app); err != nil {
		t.Fatal(err)
	}
	resources, err := os.ReadDir(filepath.Join(app, "Contents", "Resources"))
	if err != nil || len(resources) != 0 {
		t.Fatalf("unexpected bundle resources: %v, %v", resources, err)
	}
	if _, err := os.Stat(filepath.Join(app, "Contents", "Helpers", "agent.app", "Contents", "Resources")); !os.IsNotExist(err) {
		t.Errorf("unexpected helper resources: %v", err)
	}
	for _, tc := range []struct {
		name, want string
		data       []byte
	}{
		{"Info.plist", "695e54c7cf258c740b0db2b31f176d552f686f4a5ad39a28055d04e3b9af2185", infoPlist(cfg, "")},
		{"helper Info.plist", "1bb8589a632dfbc7a0c7f1b217a2adc99406d098a435fd33b5052d03cf2af80d", encodePlist(macHelperInfoPlist(cfg, cfg.MacOS.HelperApps[0]))},
		{"iOS Info.plist", "b19866c9d3e25f3815747dcba30bd26af33dfdbd4a839e2c1fec3d6292d80024", encodePlist(iosInfoPlist(cfg, iosSDK{}, nil))},
		{"desktop entry", "171d8b89a2a78f60edb57258d0acfe883051f448358eac182700d0a92c272fe3", []byte(desktopEntry(cfg))},
		{"MSIX manifest", "7bb2cb18b350c13a2097fafa218868d2090a4aa71cc3c0f23f712d4340df55e9", appxManifest(cfg, "amd64")},
		{"NSIS script", "ac787347dfaecf0211d54c47119e34797cb989a75789251fd913c2517c8d6101", []byte(nsisScript(cfg, a, "setup.exe"))},
	} {
		if got := fmt.Sprintf("%x", sha256.Sum256(tc.data)); got != tc.want {
			t.Errorf("%s SHA-256 = %s, want %s", tc.name, got, tc.want)
		}
	}
}
