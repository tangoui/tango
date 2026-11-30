package vt

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var vttestPrintCommands = regexp.MustCompile("\x1b(?:#[3456]|\\[[0-9;]*m)")

// Compare reference xterm printouts to Tango's replay of the same PTY
// output. The printouts come from xterm's media copy command.
func TestVttestRecordings(t *testing.T) {
	dir := filepath.Join("testdata", "vttest")
	files, err := filepath.Glob(filepath.Join(dir, "*.ops"))
	if err != nil || len(files) != 13 {
		t.Fatalf("found %d vttest captures in %s, want 13: %v", len(files), dir, err)
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			base := f[:len(f)-len(".ops")]
			steps := readSteps(t, f)
			b, err := os.ReadFile(base + ".json")
			if err != nil {
				t.Fatal(err)
			}
			var references map[string]string
			if err := json.Unmarshal(b, &references); err != nil {
				t.Fatal(err)
			}
			got := replay(steps, 80, 24, 7)
			if len(references) != len(got.Checkpoints) || len(references) == 0 {
				t.Fatalf("got %d pages, want %d nonempty reference pages", len(got.Checkpoints), len(references))
			}
			for _, step := range steps {
				name := step.Checkpoint
				if name == "" {
					continue
				}
				ref, ok := references[name]
				if !ok {
					t.Errorf("no reference for %s", name)
					continue
				}
				lines := bytes.Split(bytes.TrimSuffix([]byte(ref), []byte("\n")), []byte("\n"))
				screen := got.Checkpoints[name]
				if len(lines) != len(screen.Lines) {
					t.Errorf("%s: %d reference rows, %d Tango rows", name, len(lines), len(screen.Lines))
					continue
				}
				matched := true
				for y, raw := range lines {
					want := strings.TrimRight(string(vttestPrintCommands.ReplaceAll(raw, nil)), " \r")
					got := strings.TrimRight(screen.Lines[y].Text, " ")
					if want != got {
						t.Errorf("%s row %d: got %q, want %q", name, y+1, got, want)
						matched = false
						break
					}
				}
				if matched {
					t.Logf("%s: identical", name)
				}
			}
		})
	}
}
