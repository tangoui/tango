package appctl

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestLaunchExecutableArguments(t *testing.T) {
	if len(os.Args) > 3 && os.Args[2] == "--" {
		data, err := json.Marshal(os.Args[4:])
		if err != nil || os.WriteFile(os.Args[3]+".tmp", data, 0o600) != nil ||
			os.Rename(os.Args[3]+".tmp", os.Args[3]) != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "arguments.json")
	want := []string{"daemon", "id 2", "窗"}
	if err := launchExecutable(self, append([]string{"-test.run=^TestLaunchExecutableArguments$", "--", out}, want...)); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); ; {
		data, err := os.ReadFile(out)
		if err == nil {
			var got []string
			if err := json.Unmarshal(data, &got); err != nil || !slices.Equal(got, want) {
				t.Fatalf("child arguments = %q, %v, want %q", data, err, want)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := launchExecutable(filepath.Join(t.TempDir(), "absent"), nil); err == nil {
		t.Fatal("missing executable launched successfully")
	}
}
