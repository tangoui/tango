// Package videoview connects the UI layout to the player's internal frame output.
package videoview

import (
	"image"
	"time"

	"github.com/tangoui/tango/ui/paint"
)

type Frame struct {
	Texture paint.ExternalTexture
	Next    time.Time
	Finish  func(presented bool)
}

// Draw is installed by video. The player parameter avoids an import from
// the framework's internal bridge into the public video package.
var Draw func(player any, size image.Point, now time.Time, renderer any, invalidate func()) Frame
