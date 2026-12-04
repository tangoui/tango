//go:build (!darwin || ios) && (!linux || android) && !windows

package mpv

import "github.com/tangoui/tango/internal/platform"

func New(_ string, _ []Option) (Client, error) { return nil, platform.ErrUnsupported }
