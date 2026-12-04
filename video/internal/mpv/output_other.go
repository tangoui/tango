//go:build (!darwin || ios) && (!linux || android) && !windows

package mpv

import "github.com/tangoui/tango/internal/platform"

func NewOutput(Client, OutputConfig) (Output, error) { return nil, platform.ErrUnsupported }
