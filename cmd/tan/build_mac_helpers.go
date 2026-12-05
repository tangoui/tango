package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

var macHelperAppName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*$`)

func (h MacHelperApp) bundleID(cfg *Config) string {
	if h.ID != "" {
		return h.ID
	}
	return cfg.ID + "." + strings.ToLower(h.Name)
}

func validateMacHelperApps(cfg *Config) []error {
	var errs []error
	names := make(map[string]bool)
	ids := map[string]bool{strings.ToLower(cfg.ID): true}
	for _, h := range cfg.MacOS.HelperApps {
		name, id := strings.ToLower(h.Name), strings.ToLower(h.bundleID(cfg))
		switch {
		case !macHelperAppName.MatchString(h.Name):
			errs = append(errs, fmt.Errorf(`"macos.helperApps": invalid name %q`, h.Name))
		case names[name]:
			errs = append(errs, fmt.Errorf(`"macos.helperApps": %q listed twice`, h.Name))
		case !idPattern.MatchString(id):
			errs = append(errs, fmt.Errorf(`"macos.helperApps": %q id %q must be reverse-DNS`, h.Name, h.ID))
		case ids[id]:
			errs = append(errs, fmt.Errorf(`"macos.helperApps": %q id %q conflicts with another bundle`, h.Name, h.bundleID(cfg)))
		case h.DisplayName != "" && strings.TrimSpace(h.DisplayName) == "":
			errs = append(errs, fmt.Errorf(`"macos.helperApps": %q displayName must contain text`, h.Name))
		case strings.IndexFunc(h.DisplayName, unicode.IsControl) >= 0:
			errs = append(errs, fmt.Errorf(`"macos.helperApps": %q displayName must not contain control characters`, h.Name))
		}
		names[name], ids[id] = true, true
	}
	return errs
}

// writeMacHelperApps completes the helper bundles. Each has an independent
// Mach-O signature, even when the launchers load the same library.
func writeMacHelperApps(cfg *Config, app, icon string, shared bool) error {
	mainContents := filepath.Join(app, "Contents")
	for _, h := range cfg.MacOS.HelperApps {
		contents := filepath.Join(mainContents, "Helpers", h.Name+".app", "Contents")
		exeDir := filepath.Join(contents, "MacOS")
		if err := os.MkdirAll(exeDir, 0o755); err != nil {
			return err
		}
		if !shared {
			if err := copyFile(filepath.Join(mainContents, "MacOS", cfg.Exe()), filepath.Join(exeDir, h.Name), 0o755); err != nil {
				return fmt.Errorf("copy executable for helper app %s: %w", h.Name, err)
			}
		}
		info := macHelperInfoPlist(cfg, h)
		res := filepath.Join(contents, "Resources")
		if h.DisplayName == "" && len(cfg.LocalizedNames) > 0 {
			info.set("CFBundleLocalizations", cfg.AppleLocalizations())
			if err := writeAppleLocalizedNames(res, cfg.LocalizedNames, cfg.Name, " ("+h.Name+")", nil); err != nil {
				return err
			}
		}
		if icon != "" {
			if err := os.MkdirAll(res, 0o755); err != nil {
				return err
			}
			if err := copyFile(filepath.Join(mainContents, "Resources", icon+".icns"), filepath.Join(res, icon+".icns"), 0o644); err != nil {
				return fmt.Errorf("copy icon for helper app %s: %w", h.Name, err)
			}
			info.set("CFBundleIconFile", icon)
		}
		if err := os.WriteFile(filepath.Join(contents, "Info.plist"), encodePlist(info), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func macHelperInfoPlist(cfg *Config, h MacHelperApp) plist {
	name := h.DisplayName
	region := "en"
	if name == "" {
		name = cfg.Name + " (" + h.Name + ")"
		region = cfg.LocalizedNames.appleDevelopmentRegion()
	}
	return plist{
		{"CFBundleDevelopmentRegion", region},
		{"CFBundleDisplayName", name},
		{"CFBundleExecutable", h.Name},
		{"CFBundleIdentifier", h.bundleID(cfg)},
		{"CFBundleInfoDictionaryVersion", "6.0"},
		{"CFBundleName", name},
		{"CFBundlePackageType", "APPL"},
		{"CFBundleShortVersionString", cfg.Version},
		{"CFBundleVersion", cfg.Version},
		{"LSMinimumSystemVersion", firstNonEmpty(cfg.MacOS.MinVersion, "11.0")},
		{"LSUIElement", true},
	}
}

func macHelperEntries(app string) (string, []os.DirEntry, error) {
	dir := filepath.Join(app, "Contents", "Helpers")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	return dir, entries, err
}

func isMacHelperApp(entry os.DirEntry) bool {
	return entry.IsDir() && strings.EqualFold(filepath.Ext(entry.Name()), ".app")
}

func adhocSignMacApp(ctx context.Context, app string) error {
	if err := signMacLibraries(app, func(library string) error {
		return adhocSign(ctx, library)
	}); err != nil {
		return err
	}
	dir, entries, err := macHelperEntries(app)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if isMacHelperApp(entry) {
			if err := adhocSign(ctx, filepath.Join(dir, entry.Name())); err != nil {
				return fmt.Errorf("sign helper %s: %w", entry.Name(), err)
			}
		}
	}
	return adhocSign(ctx, app)
}
