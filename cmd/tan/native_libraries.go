package main

import (
	"bytes"
	"context"
	"debug/macho"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// NativeLibrary ships one dynamic library and optional license files.
type NativeLibrary struct {
	Target   string   `json:"target"`             // darwin or windows, optionally followed by /amd64, /arm64 or /universal (macOS)
	Path     string   `json:"path"`               // .dylib or .dll, relative to the project directory or absolute
	Licenses []string `json:"licenses,omitempty"` // license files, relative to the project directory or absolute
}

func validateNativeLibraries(libs []NativeLibrary) []error {
	var errs []error
	for i, lib := range libs {
		goos, arch, exact := strings.Cut(lib.Target, "/")
		if goos != "darwin" && goos != "windows" || exact && arch != "amd64" && arch != "arm64" && !(goos == "darwin" && arch == "universal") {
			errs = append(errs, fmt.Errorf("nativeLibraries[%d].target: invalid desktop library target %q", i, lib.Target))
			continue
		}
		ext := ".dylib"
		if goos == "windows" {
			ext = ".dll"
		}
		if !validNativePath(lib.Path) || !strings.EqualFold(filepath.Ext(lib.Path), ext) {
			errs = append(errs, fmt.Errorf("nativeLibraries[%d].path: expected a %s file path", i, ext))
		}
		for j, file := range lib.Licenses {
			if !validNativePath(file) {
				errs = append(errs, fmt.Errorf("nativeLibraries[%d].licenses[%d]: expected a file path", i, j))
			}
		}
	}
	return errs
}

func validNativePath(p string) bool {
	base := filepath.Base(p)
	return strings.TrimSpace(p) != "" && base != "." && base != ".." &&
		filepath.IsLocal(base) && !strings.ContainsAny(base, "\x00\r\n\\/:*?\"<>|") && !strings.ContainsAny(p, "\x00\r\n")
}

type payloadFile struct{ src, dst string }

func bundleNativeLibraries(ctx context.Context, cfg *Config, a *artifact) error {
	libraryDir, licenseDir := a.dir, filepath.Join(a.dir, "licenses")
	if a.target.OS == "darwin" {
		contents := filepath.Join(a.path, "Contents")
		libraryDir = filepath.Join(contents, "Frameworks")
		licenseDir = filepath.Join(contents, "Resources", "licenses")
	}
	var libraries, licenses []payloadFile
	destinations := make(map[string]string)
	add := func(files *[]payloadFile, dir, file string, dedup bool) error {
		src := filepath.Clean(file)
		if !filepath.IsAbs(src) {
			src = cfg.Path(src)
		}
		dst := filepath.Join(dir, filepath.Base(src))
		key := strings.ToLower(dst)
		if previous, exists := destinations[key]; exists {
			if dedup && src == previous {
				return nil
			}
			return fmt.Errorf("nativeLibraries: %s and %s share destination %s", previous, src, dst)
		}
		if _, err := os.Lstat(dst); err == nil {
			return fmt.Errorf("nativeLibraries: destination %s already exists", dst)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		destinations[key] = src
		*files = append(*files, payloadFile{src: src, dst: dst})
		return nil
	}
	for _, lib := range cfg.NativeLibraries {
		if lib.Target != a.target.OS && lib.Target != a.target.String() {
			continue
		}
		if err := add(&libraries, libraryDir, lib.Path, false); err != nil {
			return err
		}
		for _, license := range lib.Licenses {
			if err := add(&licenses, licenseDir, license, true); err != nil {
				return err
			}
		}
	}
	if len(libraries) == 0 {
		return nil
	}
	aliases := make(map[string]string)
	if a.target.OS == "darwin" {
		for _, file := range libraries {
			info, err := scanMachO(file.src)
			if err != nil {
				return fmt.Errorf("native library %s: %w", file.src, err)
			}
			if !info.supports(a.target.Arch) || len(info.ids) == 0 {
				return fmt.Errorf("native library %s is not a dylib for %s", file.src, a.target)
			}
			base := filepath.Base(file.dst)
			for _, key := range append(info.ids, base) {
				if prev := aliases[key]; prev != "" && prev != base {
					return fmt.Errorf("native library install name %s is shared by %s and %s", key, prev, base)
				}
				aliases[key] = base
			}
		}
	}
	for _, group := range []struct {
		files []payloadFile
		dir   string
		mode  fs.FileMode
		out   *[]string
	}{
		{libraries, libraryDir, 0755, &a.libraries},
		{licenses, licenseDir, 0644, &a.licenses},
	} {
		if len(group.files) == 0 {
			continue
		}
		if err := os.MkdirAll(group.dir, 0755); err != nil {
			return err
		}
		for _, file := range group.files {
			info, err := os.Stat(file.src)
			if err != nil {
				return fmt.Errorf("native payload %s: %w", file.src, err)
			}
			if !info.Mode().IsRegular() {
				return fmt.Errorf("native payload %s must be a regular file", file.src)
			}
			if err := copyFile(file.src, file.dst, group.mode); err != nil {
				return fmt.Errorf("copy native payload %s: %w", file.src, err)
			}
			*group.out = append(*group.out, file.dst)
		}
	}
	if a.target.OS != "darwin" {
		return nil
	}
	binaries := append([]string{a.exe}, a.helpers...)
	for _, helper := range cfg.MacOS.HelperApps {
		binaries = append(binaries, filepath.Join(a.path, "Contents", "Helpers", helper.Name+".app", "Contents", "MacOS", helper.Name))
	}
	if cfg.MacOS.SharedExecutablePackage != "" {
		binaries = append(binaries, macSharedLibraryPath(a.path))
	}
	for _, file := range a.libraries {
		if err := relocateMachO(ctx, file, libraryDir, aliases, true); err != nil {
			return err
		}
	}
	for _, file := range binaries {
		if err := relocateMachO(ctx, file, libraryDir, aliases, false); err != nil {
			return err
		}
	}
	return nil
}

type machoInfo struct {
	arch              map[macho.Cpu]bool
	ids, dependencies []string
}

func (m machoInfo) supports(arch string) bool {
	switch arch {
	case "arm64":
		return m.arch[macho.CpuArm64]
	case "amd64":
		return m.arch[macho.CpuAmd64]
	case "universal":
		return m.arch[macho.CpuArm64] && m.arch[macho.CpuAmd64]
	}
	return false
}

func scanMachO(file string) (machoInfo, error) {
	out := machoInfo{arch: make(map[macho.Cpu]bool)}
	if fat, err := macho.OpenFat(file); err == nil {
		defer fat.Close()
		for _, slice := range fat.Arches {
			out.add(slice.File)
		}
		return out, nil
	} else if !errors.Is(err, macho.ErrNotFat) {
		return out, err
	}
	f, err := macho.Open(file)
	if err != nil {
		return out, err
	}
	defer f.Close()
	out.add(f)
	return out, nil
}

func (m *machoInfo) add(f *macho.File) {
	m.arch[f.Cpu] = true
	for _, load := range f.Loads {
		raw := load.Raw()
		if len(raw) < 24 {
			continue
		}
		cmd := f.ByteOrder.Uint32(raw)
		var dst *[]string
		switch cmd {
		case 0xd: // LC_ID_DYLIB
			dst = &m.ids
		case 0xc, 0x80000018, 0x8000001f, 0x20, 0x80000023: // load, weak, reexport, lazy, upward
			dst = &m.dependencies
		default:
			continue
		}
		offset := f.ByteOrder.Uint32(raw[8:])
		if offset < 24 || offset >= uint32(len(raw)) {
			continue
		}
		name, _, _ := bytes.Cut(raw[offset:], []byte{0})
		*dst = append(*dst, string(name))
	}
}

func relocateMachO(ctx context.Context, file, libraryDir string, aliases map[string]string, library bool) error {
	info, err := scanMachO(file)
	if err != nil {
		return fmt.Errorf("native dependency scan %s: %w", file, err)
	}
	relative, err := filepath.Rel(filepath.Dir(file), libraryDir)
	if err != nil {
		return err
	}
	args := []string{"install_name_tool"}
	if library {
		args = append(args, "-id", "@rpath/"+filepath.Base(file))
	}
	seen := make(map[string]bool)
	for _, dep := range info.dependencies {
		if seen[dep] {
			continue
		}
		seen[dep] = true
		if strings.HasPrefix(dep, "/System/Library/") || strings.HasPrefix(dep, "/usr/lib/") {
			continue
		}
		name := aliases[dep]
		if name == "" {
			name = aliases[path.Base(dep)]
		}
		if name == "" {
			if library && path.IsAbs(dep) {
				return fmt.Errorf("native library %s has unbundled dependency %s", file, dep)
			}
			continue
		}
		newPath := "@loader_path/" + path.Join(filepath.ToSlash(relative), name)
		if dep != newPath {
			args = append(args, "-change", dep, newPath)
		}
	}
	if len(args) == 1 {
		return nil
	}
	return runIn(ctx, "", nil, "xcrun", append(args, file)...)
}
