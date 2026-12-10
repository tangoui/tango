//go:build darwin || linux || windows

package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

var (
	startupPairs = flag.Int("startup-pairs", 0, "number of startup probe pairs")
	startupBase  = flag.String("startup-base", "", "baseline source directory or commit in the xtest bare repository")
)

func TestStartupProbe(t *testing.T) {
	if *startupPairs == 0 {
		t.Skip("pass -startup-pairs to run the desktop probe")
	}
	working := t.TempDir()
	current, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	env := append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
	build := func(root, name string) string {
		t.Helper()
		binary := filepath.Join(working, name)
		if runtime.GOOS == "windows" {
			binary += ".exe"
		}
		cmd := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-o", binary, "./internal/cmd/startupprobe")
		cmd.Dir, cmd.Env = root, env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", name, err, out)
		}
		return binary
	}
	b := build(current, "B")
	var a string
	if *startupBase != "" {
		base := *startupBase
		if !filepath.IsAbs(base) {
			repository := "E:/xtest/tango.git"
			if runtime.GOOS == "linux" {
				repository = "/mnt/e/xtest/tango.git"
			}
			base = extractStartupBase(t, working, repository, base)
		}
		a = build(base, "A")
	}
	env = append(env, "TANGO_LAUNCH_BACKGROUND=1", "TANGO_STARTUP_TRACE=1", "TANGO_RENDERER=", "TANGO_D3D_WARP=", "TANGO_D3D_DEBUG=")
	run := func(pair int, variant, binary string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, binary)
		if runtime.GOOS == "linux" {
			cmd = exec.CommandContext(ctx, "xvfb-run", "-a", binary)
		}
		cmd.Env = env
		created := time.Now().UnixNano()
		out, err := cmd.CombinedOutput()
		fmt.Printf("startup-pair pair=%d variant=%s parent_start_unix_ns=%d\n%s", pair, variant, created, out)
		if err != nil {
			t.Fatalf("pair %d %s: %v", pair, variant, err)
		}
		time.Sleep(750 * time.Millisecond)
	}
	for pair := 1; pair <= *startupPairs; pair++ {
		if a == "" || pair%2 == 1 {
			if a != "" {
				run(pair, "A", a)
			}
			run(pair, "B", b)
		} else {
			run(pair, "B", b)
			run(pair, "A", a)
		}
	}
}

func extractStartupBase(t *testing.T, working, repository, commit string) string {
	t.Helper()
	base := filepath.Join(working, "base")
	if err := os.Mkdir(base, 0755); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(working, "base.tar")
	for _, args := range [][]string{
		{"git", "--git-dir=" + repository, "archive", "--format=tar", "--output=" + archive, commit},
		{"tar", "-xf", archive, "-C", base},
	} {
		if out, err := exec.Command(args[0], args[1:]...).CombinedOutput(); err != nil {
			t.Fatalf("%s baseline: %v\n%s", args[0], err, out)
		}
	}
	return base
}
