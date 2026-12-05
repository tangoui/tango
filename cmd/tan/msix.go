package main

// MSIX packaging: tan package -format msix lays out a package directory
// (the executable, AppxManifest.xml, Assets) and, when the Windows SDK's
// makeappx is on PATH, packs and signs it. The app runs as a full-trust
// desktop app (Windows.FullTrustApplication + runFullTrust).

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"html"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// msixMinVersion is Windows 10 1809, the first with MSIX.
const msixMinVersion = "10.0.17763.0"

// msixAssets are the logos the manifest names, with their pixel sizes.
var msixAssets = []struct {
	name string
	size int
}{
	{"StoreLogo.png", 50},
	{"Square44x44Logo.png", 44},
	{"Square150x150Logo.png", 150},
}

// checkPackageFormat validates tan package -format before anything is built.
func checkPackageFormat(cfg *Config, format string, ts []target) error {
	switch format {
	case "":
		return nil
	case "msix":
	default:
		return checkLinuxFormats(format, ts) // linux_pkg.go
	}
	for _, t := range ts {
		if t.OS != "windows" {
			return fmt.Errorf("-format msix is for Windows targets, not %s", t)
		}
	}
	if cfg.Windows.Publisher == "" {
		return fmt.Errorf(`MSIX needs "windows.publisher" in %s: the subject of the signing certificate, like "CN=Example Ltd, O=Example Ltd, C=US"`, ConfigFile)
	}
	if n := len(cfg.ID); n < 3 || n > 50 {
		return fmt.Errorf(`MSIX package names are 3 to 50 characters; "id" %q has %d`, cfg.ID, n)
	}
	return nil
}

// msixVersion is the package version: x.y.z.0, each part at most 65535,
// a pre-release or build suffix dropped.
func msixVersion(v string) string {
	v, _, _ = strings.Cut(v, "-")
	v, _, _ = strings.Cut(v, "+")
	var parts [3]int
	for i, p := range strings.SplitN(v, ".", 3) {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			break
		}
		parts[i] = min(n, 65535)
	}
	return fmt.Sprintf("%d.%d.%d.0", parts[0], parts[1], parts[2])
}

// msixArch maps GOARCH to ProcessorArchitecture.
func msixArch(goarch string) string {
	if goarch == "amd64" {
		return "x64"
	}
	return goarch // arm64
}

// publisherDisplayName is the CN of a certificate subject.
func publisherDisplayName(subject string) string {
	for _, part := range strings.Split(subject, ",") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(part), "CN="); ok {
			return strings.Trim(v, `"`)
		}
	}
	return subject
}

// appxManifest renders AppxManifest.xml. URL schemes and file
// associations from tan.json become protocol and file-type extensions.
func appxManifest(cfg *Config, arch string, languages ...string) []byte {
	x := html.EscapeString
	exe := cfg.Exe() + ".exe"
	name := cfg.Name
	if len(languages) > 0 {
		name = "ms-resource:AppName"
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?>
<Package xmlns="http://schemas.microsoft.com/appx/manifest/foundation/windows10"
         xmlns:uap="http://schemas.microsoft.com/appx/manifest/uap/windows10"
         xmlns:rescap="http://schemas.microsoft.com/appx/manifest/foundation/windows10/restrictedcapabilities"
         IgnorableNamespaces="uap rescap">
`)
	fmt.Fprintf(&b, "  <Identity Name=\"%s\" Publisher=\"%s\" Version=\"%s\" ProcessorArchitecture=\"%s\"/>\n",
		x(cfg.ID), x(cfg.Windows.Publisher), msixVersion(cfg.Version), msixArch(arch))
	fmt.Fprintf(&b, `  <Properties>
    <DisplayName>%s</DisplayName>
    <PublisherDisplayName>%s</PublisherDisplayName>
    <Logo>Assets\StoreLogo.png</Logo>
  </Properties>
  <Dependencies>
    <TargetDeviceFamily Name="Windows.Desktop" MinVersion="%s" MaxVersionTested="10.0.26100.0"/>
  </Dependencies>
  <Resources>
    <Resource Language="en-us"/>
`, x(name), x(publisherDisplayName(cfg.Windows.Publisher)), msixMinVersion)
	for _, tag := range languages {
		if !strings.EqualFold(tag, "en-US") && tag != "und" {
			fmt.Fprintf(&b, "    <Resource Language=\"%s\"/>\n", x(tag))
		}
	}
	fmt.Fprintf(&b, `  </Resources>
  <Applications>
    <Application Id="App" Executable="%s" EntryPoint="Windows.FullTrustApplication">
      <uap:VisualElements DisplayName="%s" Description="%s" BackgroundColor="transparent" Square150x150Logo="Assets\Square150x150Logo.png" Square44x44Logo="Assets\Square44x44Logo.png"/>
`, x(exe), x(name), x(cfg.Name))
	if len(cfg.URLSchemes)+len(cfg.FileAssociations) > 0 {
		b.WriteString("      <Extensions>\n")
		for _, sc := range cfg.URLSchemes {
			fmt.Fprintf(&b, "        <uap:Extension Category=\"windows.protocol\">\n          <uap:Protocol Name=\"%s\"/>\n        </uap:Extension>\n", x(sc))
		}
		for _, f := range cfg.FileAssociations {
			ext := strings.ToLower(f.Ext)
			fmt.Fprintf(&b, "        <uap:Extension Category=\"windows.fileTypeAssociation\">\n          <uap:FileTypeAssociation Name=\"%s\">\n            <uap:DisplayName>%s</uap:DisplayName>\n            <uap:SupportedFileTypes>\n              <uap:FileType>.%s</uap:FileType>\n            </uap:SupportedFileTypes>\n          </uap:FileTypeAssociation>\n        </uap:Extension>\n",
				x(ext), x(f.Name), x(ext))
		}
		b.WriteString("      </Extensions>\n")
	}
	b.WriteString(`    </Application>
  </Applications>
  <Capabilities>
    <rescap:Capability Name="runFullTrust"/>
  </Capabilities>
</Package>
`)
	return []byte(b.String())
}

func writeMSIXNameResources(cfg *Config, root string) error {
	write := func(dir, name string) error {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		data := `<?xml version="1.0" encoding="utf-8"?>
<root>
  <resheader name="resmimetype"><value>text/microsoft-resx</value></resheader>
  <resheader name="version"><value>2.0</value></resheader>
  <data name="AppName" xml:space="preserve"><value>` + html.EscapeString(name) + `</value></data>
</root>
`
		return os.WriteFile(filepath.Join(dir, "Resources.resw"), []byte(data), 0o644)
	}
	if err := write(root, cfg.Name); err != nil {
		return err
	}
	// A default language is required by MakePRI. "und" keeps an
	// English translation from becoming the default on other systems.
	if err := write(filepath.Join(root, "lang-und"), cmp.Or(cfg.LocalizedNames["und"], cfg.Name)); err != nil {
		return err
	}
	for _, tag := range sortedKeys(cfg.LocalizedNames) {
		if tag == "und" {
			continue
		}
		if err := write(filepath.Join(root, "lang-"+tag), cfg.LocalizedNames[tag]); err != nil {
			return err
		}
	}
	return nil
}

// Keep all language qualifiers in the main PRI so the MSIX can install
// directly without a bundle or separate resource packs.
const msixPRIConfig = `<?xml version="1.0" encoding="utf-8"?>
<resources targetOsVersion="10.0.0" majorVersion="1">
  <index root="\" startIndexAt="\">
    <default><qualifier name="Language" value="und"/></default>
    <indexer-config type="folder" foldernameAsQualifier="true" filenameAsQualifier="true" qualifierDelimiter="."/>
    <indexer-config type="resw" convertDotsToSlashes="true" initialPath=""/>
  </index>
</resources>
`

func localizeMSIX(ctx context.Context, cfg *Config, arch, layout string) error {
	if len(cfg.LocalizedNames) == 0 {
		return nil
	}
	tool, err := exec.LookPath("makepri")
	if err != nil {
		warnf("makepri is not on PATH: MSIX will use the default app name %q", cfg.Name)
		return nil
	}
	work, err := os.MkdirTemp("", "tan-pri-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	root := filepath.Join(work, "strings")
	if err := writeMSIXNameResources(cfg, root); err != nil {
		return err
	}
	config := filepath.Join(work, "priconfig.xml")
	if err := os.WriteFile(config, []byte(msixPRIConfig), 0o644); err != nil {
		return err
	}
	pri := filepath.Join(work, "resources.pri")
	if err := runIn(ctx, "", nil, tool, "new", "/pr", root, "/cf", config, "/in", cfg.ID, "/of", pri); err != nil {
		return err
	}
	languages := sortedKeys(cfg.LocalizedNames)
	if err := copyFile(pri, filepath.Join(layout, "resources.pri"), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(layout, "AppxManifest.xml"), appxManifest(cfg, arch, languages...), 0o644)
}

// writeMSIXLayout writes the package directory: the executable, the
// manifest and the logos (scaled from tan.json's icon, or tan's default
// icon when there is none).
func writeMSIXLayout(cfg *Config, a artifact, layout string) error {
	if err := os.RemoveAll(layout); err != nil {
		return err
	}
	assets := filepath.Join(layout, "Assets")
	if err := os.MkdirAll(assets, 0o755); err != nil {
		return err
	}
	if err := copyFile(a.exe, filepath.Join(layout, cfg.Exe()+".exe"), 0o755); err != nil {
		return err
	}
	if err := copyDesktopHelpers(a.helpers, filepath.Join(layout, "cli")); err != nil {
		return err
	}
	for _, library := range a.libraries {
		if err := copyFile(library, filepath.Join(layout, filepath.Base(library)), 0o755); err != nil {
			return err
		}
	}
	if len(a.licenses) != 0 {
		dir := filepath.Join(layout, "licenses")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		for _, license := range a.licenses {
			if err := copyFile(license, filepath.Join(dir, filepath.Base(license)), 0o644); err != nil {
				return err
			}
		}
	}
	if err := os.WriteFile(filepath.Join(layout, "AppxManifest.xml"), appxManifest(cfg, a.target.Arch), 0o644); err != nil {
		return err
	}
	src, err := msixLogo(cfg)
	if err != nil {
		return fmt.Errorf("MSIX logo: %w", err)
	}
	for _, as := range msixAssets {
		b, err := pngBytes(scaleIcon(src, as.size)) // icon_desktop.go
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(assets, as.name), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// msixLogo is the Windows desktop icon (icon_desktop.go): "icons.windows"
// when it is a PNG, else the shape derived from the master icon, else the
// derived shape of tan's default icon.
func msixLogo(cfg *Config) (image.Image, error) {
	override := cfg.Icons.Windows
	if strings.EqualFold(filepath.Ext(override), ".ico") {
		override = ""
	}
	img, err := desktopIconImage(cfg, "windows", override)
	if err != nil || img != nil {
		return img, err
	}
	master, err := png.Decode(bytes.NewReader(defaultIcon(cfg.Name))) // init.go
	if err != nil {
		return nil, err
	}
	return desktopIcon(master), nil
}

// packageMSIX makes <base>-msix (the layout) and, with makeappx, <base>.msix,
// signed when a certificate is configured.
func packageMSIX(ctx context.Context, cfg *Config, a artifact) ([]string, error) {
	signer, sign, err := packageSigner(cfg)
	if err != nil {
		return nil, err
	}
	if sign {
		for _, executable := range append([]string{a.exe}, a.helpers...) {
			if err := signWindowsFile(ctx, signer, executable); err != nil {
				return nil, err
			}
		}
	}
	base := filepath.Join(filepath.Dir(a.dir), artifactBaseOf(cfg, a))
	layout := base + "-msix"
	if err := writeMSIXLayout(cfg, a, layout); err != nil {
		return nil, err
	}
	made := []string{layout}
	if err := localizeMSIX(ctx, cfg, a.target.Arch, layout); err != nil {
		return made, err
	}
	tool, err := exec.LookPath("makeappx")
	if err != nil {
		warnf("makeappx is not on PATH: wrote the package layout %s; pack it on Windows with: makeappx pack /d <layout> /p <name>.msix, then tan sign it", filepath.Base(layout))
		return made, nil
	}
	msix := base + ".msix"
	if err := runIn(ctx, "", nil, tool, "pack", "/d", layout, "/p", msix, "/o"); err != nil {
		return made, err
	}
	made = append(made, msix)
	if sign {
		if err := signWindowsFile(ctx, signer, msix); err != nil {
			return made, err
		}
	} else {
		warnf("%s is unsigned: Windows installs only signed MSIX packages", filepath.Base(msix))
	}
	return made, nil
}
