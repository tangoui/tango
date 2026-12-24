// Package paintstate connects internal paint consumers across package boundaries.
package paintstate

import (
	"image"
	"image/color"

	"github.com/tangoui/tango/ui/geom"
)

// EqualOp is installed by paint. It compares recorded commands for the shadow.
var EqualOp func(a, b any) bool

// Transformed is installed by ui. It reads the current node transform.
var Transformed func(context any) bool

// TranslateOp is installed by paint. It translates the coordinates of a
// recorded command by dx and dy in logical pixels.
var TranslateOp func(op any, dx, dy float32) any

// RetainCPUFrame is installed by paint. The Runner calls it when retained
// damage proves that no pixel changed and no operation requires replay.
var RetainCPUFrame func(renderer any, size geom.Size, scale float32, background color.NRGBA) bool

// UseCPUFrame is installed by paint. It prepares the window's writable
// frame and reports when the previous pixels can no longer be retained.
var UseCPUFrame func(renderer any, target func(image.Rectangle) *image.RGBA, size geom.Size, scale float32) bool
