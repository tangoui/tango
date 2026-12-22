//go:build !tango_dev

package ui

import (
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

type translationChecks struct{}
type translationProbe struct{}

func (*Context) noteTranslationRectRead() {}

func (*Context) verifyTranslationInvariant(*node, *paint.List, geom.Rect, bool) {}

func (*node) noteScrollPainter(int, string)                    {}
func (*Context) observeTranslationChecks(func(string, string)) {}
