//go:build tango_dev

package ui

import (
	"fmt"
	"log"
	"math/rand/v2"
	"reflect"
	"runtime"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/internal/paintstate"
	"github.com/tangoui/tango/ui/paint"
)

type translationChecks struct {
	code [2]uintptr
	name [2]string
}

func (n *node) noteScrollPainter(phase int, name string) {
	n.coldBlock().translationChecked.name[phase] = name
	n.coldBlock().translationChecked.code[phase] = 0
}

type translationProbe struct {
	absoluteRead *bool
	observe      func(string, string)
}

func (c *Context) observeTranslationChecks(fn func(string, string)) { c.translationProbe.observe = fn }

var translationInvariantReport func(string)

func (c *Context) noteTranslationRectRead() {
	if read := c.translationProbe.absoluteRead; read != nil {
		*read = true
	}
}

func (c *Context) verifyTranslationInvariant(n *node, list *paint.List, r geom.Rect, over bool) {
	fn, phase := n.paint, 0
	if over {
		fn, phase = n.over, 1
	} else if label := n.labelPainter(); label != nil {
		fn = label.paint
	}
	if fn == nil {
		return
	}
	code := reflect.ValueOf(fn).Pointer()
	// Wait for the real first paint to initialize animation state. An
	// in-flight clock also prevents reuseTranslatedPaint from probing.
	if (code == buttonScrollPaintCode || code == checkboxScrollPaintCode) && c.paintDeps[n] == nil {
		return
	}
	if n.cold != nil && n.cold.translationChecked.code[phase] == code {
		return
	}
	n.coldBlock().translationChecked.code[phase] = code
	var problem string
	if name := n.coldBlock().translationChecked.name[phase]; name != "" && c.translationProbe.observe != nil {
		defer func() { c.translationProbe.observe(name, problem) }()
	}
	absoluteRead := false
	c.translationProbe.absoluteRead = &absoluteRead
	defer func() { c.translationProbe.absoluteRead = nil }()
	if label := n.labelWidget; label != nil {
		saved := *label
		defer func() { *label = saved }()
	}
	record := func(rect geom.Rect) []paint.Op {
		// Check the painter before renderer-specific rounding. Reuse checks
		// RoundShapeBounds separately in stablePaintRounding.
		probe := paint.List{Background: list.Background, IconStyle: list.IconStyle}
		fn(&probe, rect)
		return probe.Ops
	}
	origin := geom.Rect{W: r.W, H: r.H}
	base := record(origin)
	rng := rand.New(rand.NewPCG(uint64(n.id), uint64(phase)))
	for _, frac := range []float32{0, 0.5} {
		dx, dy := float32(1+rng.IntN(8))+frac, float32(1+rng.IntN(8))+frac
		if verticalScrollPaint(n) {
			dx = 0 // Table glyph origins snap horizontally.
		}
		moved := record(origin.Offset(dx, dy))
		if !absoluteRead && sameTranslatedCommands(base, moved, dx, dy) {
			continue
		}
		name := runtime.FuncForPC(code).Name()
		reason := fmt.Sprintf("commands differ at offset (%g, %g)", dx, dy)
		if absoluteRead {
			reason = "read absolute geometry through RectOf"
		}
		message := fmt.Sprintf("paint translation: %s (%s, %x): %s", name, n.kind, n.id, reason)
		problem = message
		if translationInvariantReport != nil {
			translationInvariantReport(message)
		} else {
			log.Print(message)
		}
		return
	}
}

func sameTranslatedCommands(base, moved []paint.Op, dx, dy float32) bool {
	if len(base) != len(moved) {
		return false
	}
	var shift scrollPaintTranslation
	for i, op := range base {
		if !paintstate.EqualOp(shift.command(op, dx, dy), moved[i]) {
			return false
		}
	}
	return true
}
