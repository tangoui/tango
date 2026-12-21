package ui

import (
	"slices"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

type damageOpFlags uint8

const (
	damageHints damageOpFlags = 1 << iota
	damageUnsafe
	damageBlur
	damageUnbounded
	damageCPUReplay
)

func (s *fpState) damageFlags(ops []paint.Op) (hints, unsafe, blur bool) {
	if !s.frameReady {
		return scanDamageOps(ops, s.ownedImages)
	}
	return s.frameFlags&damageHints != 0, s.frameFlags&damageUnsafe != 0, s.frameFlags&damageBlur != 0
}

func (s *fpState) classifyNode(index int32, ops paintCommands) {
	rec := s.freshRecord(index)
	var depth int
	var flags damageOpFlags
	classify := func(start, end int32) {
		at := int(start)
		ops.visit(at, int(end), func(span []paint.Op) {
			for _, op := range span {
				switch op.(type) {
				case paint.Damage, paint.ScrollRegion:
					flags |= damageHints
				case paint.BackdropBlur:
					flags |= damageBlur | damageUnsafe
				case paint.Image:
					flags |= damageCPUReplay
					if _, found := slices.BinarySearch(s.ownedImages, at); !found {
						flags |= damageUnsafe
					}
				case paint.PushClip, paint.PushTransform, paint.PushOpacity:
					depth++
				case paint.Pop:
					if depth == 0 {
						flags |= damageUnbounded
					} else {
						depth--
					}
				case paint.FillRect, paint.StrokeRect, paint.ShadowRect, paint.FillPath,
					paint.LinearGradient, paint.Gradient, paint.Checker, paint.Text:
				default:
					flags |= damageUnsafe
				}
				at++
			}
		})
	}
	classify(rec.a0, rec.a1)
	wantDepth := 0
	if rec.clips {
		wantDepth++
	}
	if rec.opacity > 0 {
		wantDepth++
	}
	if depth != wantDepth {
		flags |= damageUnbounded
	}
	classify(rec.b0, rec.b1)
	if depth != 0 {
		flags |= damageUnbounded
	}
	rec.flags = flags
	rec.self = rec.self || flags&damageHints != 0
	s.noteDamageRecord(index, flags)
}

func (s *fpState) noteDamageRecord(index int32, flags damageOpFlags) {
	s.frameFlags |= flags
	if flags&(damageHints|damageBlur) != 0 {
		s.hintRecords = append(s.hintRecords, paintRange{int(index), int(index) + 1})
	}
}

func (c *Context) incrementalDamage(dam []geom.Rect, ops []paint.Op, inferred bool) ([]geom.Rect, bool) {
	if !c.fp.frameReady {
		return c.fingerprintDamage(dam, ops, inferred)
	}
	return c.damageFromRecords(dam, c.paintCommands(ops), inferred, true)
}

// addRetainedBlurDamage reads only records that emitted hints or backdrop
// filters. A custom group open across child painters needs the full stack.
func (s *fpState) addRetainedBlurDamage(l *paint.List, commands paintCommands, scale float32) {
	if !s.frameReady || s.frameFlags&damageUnbounded != 0 {
		geometry := blurDamageGeometry{stack: []geom.Affine{geom.Identity()}}
		commands.visit(0, commands.len(), func(span []paint.Op) { geometry.scan(span, scale) })
		geometry.appendDamage(l)
		return
	}
	var geometry blurDamageGeometry
	scan := func(span []paint.Op) { geometry.scan(span, scale) }
	scanRecord := func(rec fpNode) {
		m := geom.Identity()
		if rec.xfOn {
			m = rec.xf
		}
		geometry.stack = append(geometry.stack[:0], m)
		commands.visit(int(rec.a0), int(rec.a1), scan)
		commands.visit(int(rec.b0), int(rec.b1), scan)
	}
	for _, span := range s.hintRecords {
		for i := span.lo; i < span.hi; i++ {
			rec := s.previousRecord(int32(i))
			if rec.flags&(damageHints|damageBlur) != 0 {
				scanRecord(rec)
			}
		}
	}
	geometry.stack = append(geometry.stack[:0], geom.Identity())
	commands.visit(s.paintEnd, commands.len(), scan)
	geometry.appendDamage(l)
}
