package ui

import (
	"reflect"
	"sort"

	"github.com/tangoui/tango/ui/paint"
)

// paintCommands presents the frame in draw order while its unchanged spans
// are still in the renderer buffer and its new commands are being recorded.
type paintCommands struct {
	recorded, previous []paint.Op
	kept               []retainedOps
	scanned            *int
}

func (p paintCommands) len() int {
	if len(p.kept) == 0 {
		return len(p.recorded)
	}
	last := p.kept[len(p.kept)-1]
	return len(p.recorded) + last.end - last.recordedAt
}

func (p paintCommands) visit(start, end int, visit func([]paint.Op)) {
	if p.scanned != nil {
		*p.scanned += end - start
	}
	if start == end {
		return
	}
	if len(p.kept) == 0 {
		visit(p.recorded[start:end])
		return
	}
	first := sort.Search(len(p.kept), func(i int) bool { return p.kept[i].end > start })
	omitted := 0
	if first > 0 {
		prior := p.kept[first-1]
		omitted = prior.end - prior.recordedAt
	}
	for _, span := range p.kept[first:] {
		lo := span.end - (span.old.hi - span.old.lo)
		if start < lo {
			hi := min(lo, end)
			visit(p.recorded[start-omitted : hi-omitted])
			start = hi
		}
		if start == end {
			return
		}
		hi := min(span.end, end)
		visit(p.previous[span.old.lo+start-lo : span.old.lo+hi-lo])
		start = hi
		if start == end {
			return
		}
		omitted = span.end - span.recordedAt
	}
	visit(p.recorded[start-omitted : end-omitted])
}

func (p paintCommands) snapshot() []paint.Op {
	p.scanned = nil
	ops := make([]paint.Op, 0, p.len())
	p.visit(0, p.len(), func(span []paint.Op) { ops = append(ops, span...) })
	return ops
}

func (c *Context) paintCommands(recorded []paint.Op) paintCommands {
	return paintCommands{recorded: recorded, previous: c.fp.prevOps, kept: c.paintSubtrees.kept, scanned: &c.fp.scannedCommands}
}

func (c *Context) paintCommandCount(l *paint.List) int {
	return len(l.Ops) + c.paintSubtrees.omitted
}

// Public custom painters receive the whole recorded prefix. Materialize it
// before calling them because they may read or edit List.Ops directly.
func (c *Context) materializePaintPrefix(l *paint.List) {
	if c.paintSubtrees.omitted == 0 {
		return
	}
	l.Ops = c.paintCommands(l.Ops).snapshot()
	c.paintSubtrees.copiedCommands += len(l.Ops)
	c.paintSubtrees.kept = c.paintSubtrees.kept[:0]
	c.paintSubtrees.omitted = 0
	c.paintSubtrees.recordWholeList = true
}

var labelPaintCode = reflect.ValueOf((*Label)(nil).paint).Pointer()
var boxPaintCode = reflect.ValueOf((*Box)(nil).paintBox).Pointer()
var scrollPaintCode = reflect.ValueOf(scrollBarPainter{}.paint).Pointer()

func appendOnlyPainter(painter PaintFunc, code uintptr) bool {
	return painter == nil || reflect.ValueOf(painter).Pointer() == code
}
