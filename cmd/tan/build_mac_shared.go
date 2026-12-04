package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"unicode"
)

const macSharedLibraryName = "libtango-app.dylib"

const macSharedLauncher = `
extern void TangoMain(int argc, char **argv);

int main(int argc, char **argv) {
    TangoMain(argc, argv);
    return 0;
}
`

func validMacSharedPackage(pkg string) bool {
	path, ok := strings.CutPrefix(pkg, "./")
	return ok && path != "." && fs.ValidPath(path) &&
		!strings.Contains(path, "...") && !strings.ContainsRune(path, '\\') &&
		strings.IndexFunc(path, unicode.IsSpace) < 0
}

func macSharedLibraryPath(app string) string {
	return filepath.Join(app, "Contents", "Frameworks", macSharedLibraryName)
}

func signMacLibraries(app string, sign func(string) error) error {
	dir := filepath.Dir(macSharedLibraryPath(app))
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !strings.EqualFold(filepath.Ext(entry.Name()), ".dylib") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("macOS library %s must be a regular file", path)
		}
		if err := sign(path); err != nil {
			return fmt.Errorf("sign macOS library %s: %w", path, err)
		}
	}
	return nil
}

func buildMacSharedExecutable(ctx context.Context, cfg *Config, t target, a artifact, debug bool, features buildFeatures) error {
	if runtime.GOOS != "darwin" {
		return errors.New("macos.sharedExecutablePackage builds require macOS with Xcode command line tools")
	}
	temp, err := os.MkdirTemp(a.dir, "mac-shared-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	source := filepath.Join(temp, "launcher.c")
	if err := os.WriteFile(source, []byte(macSharedLauncher), 0o644); err != nil {
		return err
	}
	archs := []string{t.Arch}
	if t.Arch == "universal" {
		archs = []string{"amd64", "arm64"}
	}
	mainParts := make([]string, 0, len(archs))
	helperParts := make([]string, 0, len(archs))
	libraryParts := make([]string, 0, len(archs))
	min := macSharedDeploymentTarget(cfg.MacOS.MinVersion)
	for _, arch := range archs {
		dir := filepath.Join(temp, arch)
		if err := os.Mkdir(dir, 0o755); err != nil {
			return err
		}
		library := filepath.Join(dir, macSharedLibraryName)
		main := filepath.Join(dir, "main")
		helper := filepath.Join(dir, "helper")
		if err := buildMacSharedLibrary(ctx, cfg, target{"darwin", arch}, library, min, debug, features); err != nil {
			return err
		}
		if err := linkMacSharedLauncher(ctx, arch, min, source, library, "@executable_path/../Frameworks", main); err != nil {
			return err
		}
		mainParts = append(mainParts, main)
		libraryParts = append(libraryParts, library)
		if len(cfg.MacOS.HelperApps) > 0 {
			if err := linkMacSharedLauncher(ctx, arch, min, source, library, "@executable_path/../../../../Frameworks", helper); err != nil {
				return err
			}
			helperParts = append(helperParts, helper)
		}
	}
	if err := writeMacSharedSlices(ctx, a.exe, mainParts); err != nil {
		return err
	}
	if err := writeMacSharedSlices(ctx, macSharedLibraryPath(a.path), libraryParts); err != nil {
		return err
	}
	for _, h := range cfg.MacOS.HelperApps {
		exe := filepath.Join(a.path, "Contents", "Helpers", h.Name+".app", "Contents", "MacOS", h.Name)
		if err := writeMacSharedSlices(ctx, exe, helperParts); err != nil {
			return err
		}
	}
	return nil
}

func macSharedDeploymentTarget(configured string) string {
	// The Go toolchain's Darwin objects require macOS 13 or newer.
	major, _, _ := strings.Cut(configured, ".")
	version, _ := strconv.Atoi(major)
	if version < 13 {
		return "13.0"
	}
	return configured
}

func buildMacSharedLibrary(ctx context.Context, cfg *Config, t target, library, min string, debug bool, features buildFeatures) error {
	args := cfg.goBuildArgs(t, library, debug, features)
	if !cfg.CGO {
		// Preserve the standard library behavior of the default non-cgo build.
		args[2] += ",netgo,osusergo"
	}
	args[len(args)-1] = "-buildmode=c-shared"
	args = append(args, cfg.MacOS.SharedExecutablePackage)
	cppFlags := strings.TrimSpace(os.Getenv("CGO_CPPFLAGS") + " -mmacosx-version-min=" + min)
	env := []string{
		"CGO_ENABLED=1", "GOOS=darwin", "GOARCH=" + t.Arch,
		"MACOSX_DEPLOYMENT_TARGET=" + min, "CGO_CPPFLAGS=" + cppFlags,
	}
	if err := runIn(ctx, cfg.dir, env, "go", args...); err != nil {
		return fmt.Errorf("build shared macOS library: %w", err)
	}
	return runIn(ctx, "", nil, "xcrun", "install_name_tool", "-id", "@rpath/"+macSharedLibraryName, library)
}

func linkMacSharedLauncher(ctx context.Context, arch, min, source, library, rpath, out string) error {
	if arch == "amd64" {
		arch = "x86_64"
	}
	return runIn(ctx, "", nil, "xcrun", "clang", "-arch", arch, "-mmacosx-version-min="+min, "-Os",
		"-o", out, source, library, "-Wl,-rpath,"+rpath)
}

func writeMacSharedSlices(ctx context.Context, out string, parts []string) error {
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	if len(parts) == 1 {
		return copyFile(parts[0], out, 0o755)
	}
	return runIn(ctx, "", nil, "xcrun", append([]string{"lipo", "-create", "-output", out}, parts...)...)
}
