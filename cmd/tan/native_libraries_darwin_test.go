//go:build darwin

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestNativeDarwinRelocation(t *testing.T) {
	if out, err := exec.CommandContext(t.Context(), "xcrun", "--find", "clang").CombinedOutput(); err != nil {
		t.Skipf("Xcode tools unavailable: %v %s", err, out)
	}
	root := t.TempDir()
	cfg := &Config{dir: root, NativeLibraries: []NativeLibrary{
		{Target: "darwin", Path: "libsupport.dylib", Licenses: []string{"COPYING.txt"}},
		{Target: "darwin", Path: "libvideo.2.dylib", Licenses: []string{"COPYING.txt"}},
	}}
	dir := t.TempDir()
	app := filepath.Join(dir, "Video.app")
	exe := filepath.Join(app, "Contents", "MacOS", "Video")
	if err := os.MkdirAll(filepath.Dir(exe), 0755); err != nil {
		t.Fatal(err)
	}
	write := func(file, contents string) string {
		t.Helper()
		destination := filepath.Join(root, file)
		if err := os.WriteFile(destination, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
		return destination
	}
	clang := func(args ...string) {
		t.Helper()
		if out, err := exec.CommandContext(t.Context(), "xcrun", append([]string{"clang", "-Wl,-headerpad_max_install_names"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("clang: %v\n%s", err, out)
		}
	}
	support := filepath.Join(root, "libsupport.dylib")
	video := filepath.Join(root, "libvideo.2.dylib")
	clang("-dynamiclib", "-install_name", support, "-o", support, write("support.c", "int support(void) { return 7; }"))
	clang("-dynamiclib", "-install_name", video, "-o", video, write("video.c", "int support(void); int video(void) { return support(); }"), support)
	clang("-o", exe, write("main.c", "int video(void); int main(void) { return video() != 7; }"), video)
	write("COPYING.txt", "Example license")
	a := artifact{target: target{"darwin", runtime.GOARCH}, dir: dir, path: app, exe: exe}
	if err := bundleNativeLibraries(t.Context(), cfg, &a); err != nil {
		t.Fatal(err)
	}
	if len(a.libraries) != 2 || len(a.licenses) != 1 {
		t.Fatalf("artifact payload: %v %v", a.libraries, a.licenses)
	}
	aux, err := scanMachO(a.libraries[1])
	if err != nil || !slices.Contains(aux.ids, "@rpath/libvideo.2.dylib") || !slices.Contains(aux.dependencies, "@loader_path/libsupport.dylib") {
		t.Fatalf("bundled dylib load commands: %+v, %v", aux, err)
	}
	for _, old := range []string{support, video} {
		if err := os.Remove(old); err != nil {
			t.Fatal(err)
		}
	}
	for _, binary := range append(a.libraries, exe) {
		if err := adhocSign(t.Context(), binary); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.CommandContext(t.Context(), exe).CombinedOutput(); err != nil {
		t.Fatalf("launch relocated fixture: %v\n%s", err, out)
	}
}
