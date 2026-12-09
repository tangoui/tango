//go:build (darwin && !ios) || (linux && !android) || windows

package mpv

import (
	"fmt"
	"strings"
	"testing"
)

func TestNewScriptOptions(t *testing.T) {
	for _, tt := range []struct {
		option Option
		status int32
		ok     bool
	}{
		{Option{Name: "load-scripts", Value: "no"}, -5, true},
		{Option{Name: "osc", Value: "no"}, -5, true},
		{Option{Name: "load-scripts", Value: "no"}, 0, true},
		{Option{Name: "osc", Value: "no"}, -7, false},
		{Option{Name: "osc", Value: "yes"}, -5, false},
		{Option{Name: "idle", Value: "yes"}, -5, false},
	} {
		t.Run(fmt.Sprintf("%s=%s/%d", tt.option.Name, tt.option.Value, tt.status), func(t *testing.T) {
			var set, initialized, destroyed bool
			api := &library{
				create: func() uintptr { return 1 },
				setOption: func(_ uintptr, name, value string) int32 {
					if name != tt.option.Name || value != tt.option.Value {
						t.Fatalf("set option %s=%s, want %+v", name, value, tt.option)
					}
					set = true
					return tt.status
				},
				initialize:  func(uintptr) int32 { initialized = true; return 0 },
				destroy:     func(uintptr) { destroyed = true },
				errorString: func(int32) string { return "test error" },
			}
			path := t.Name()
			loadedLibraries.Lock()
			loadedLibraries.byPath[path] = api
			loadedLibraries.Unlock()
			t.Cleanup(func() {
				loadedLibraries.Lock()
				delete(loadedLibraries.byPath, path)
				loadedLibraries.Unlock()
			})

			client, err := New(path, []Option{tt.option})
			if client != nil {
				client.Close()
			}
			if tt.ok {
				if err != nil || client == nil {
					t.Fatalf("New = %v, %v, want initialized client", client, err)
				}
			} else if client != nil || err == nil || !strings.Contains(err.Error(), fmt.Sprintf("set %s: test error (%d)", tt.option.Name, tt.status)) {
				t.Fatalf("New = %v, %v, want original option error", client, err)
			}
			if !set || initialized != tt.ok || !destroyed {
				t.Fatalf("set=%t initialized=%t destroyed=%t", set, initialized, destroyed)
			}
		})
	}
}
