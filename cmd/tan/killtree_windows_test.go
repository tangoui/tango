package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestKillTree ends the fake dev server's tree, grandchild included, and
// leaves an unrelated process alone.
func TestKillTree(t *testing.T) {
	if testing.Short() {
		t.Skip("starts processes")
	}
	other := exec.Command("ping", "-n", "60", "127.0.0.1")
	if err := other.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = other.Process.Kill(); _ = other.Wait() }()

	dir := t.TempDir()
	cmd := shellCommand(fakeDevServer)
	cmd.Dir = dir
	p, err := startProcess(cmd)
	if err != nil {
		t.Fatal(err)
	}
	var child string
	for deadline := time.Now().Add(30 * time.Second); child == ""; {
		if b, err := os.ReadFile(filepath.Join(dir, "child.pid")); err == nil && len(strings.TrimSpace(string(b))) > 0 {
			child = strings.TrimSpace(string(b))
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the fake dev server did not start its child")
		}
		time.Sleep(20 * time.Millisecond)
	}

	killTree(uint32(cmd.Process.Pid))
	select {
	case <-p.done:
	case <-time.After(10 * time.Second):
		t.Fatal("the tree's leader is still running")
	}
	assertGone(t, child)
	if !processAlive(other.Process.Pid) {
		t.Error("killTree ended an unrelated process")
	}
}
