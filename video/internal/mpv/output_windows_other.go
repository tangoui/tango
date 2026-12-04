//go:build windows && !amd64 && !arm64

package mpv

import "github.com/tangoui/tango/internal/platform"

func NewOutput(Client, OutputConfig) (Output, error) { return nil, platform.ErrUnsupported }
