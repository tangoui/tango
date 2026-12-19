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
)

func (s *fpState) damageFlags(ops []paint.Op) (hints, unsafe, blur bool) {
	if !s.frameReady {
		return scanDamageOps(ops, s.ownedImages)
	}
	return s.frameFlags&damageHints != 0, s.frameFlags&damageUnsafe != 0, s.frameFlags&damageBlur != 0
}

func (s *fpState) classifyNode(index int32, ops []paint.Op) {
	rec := &s.cur[index]
	var depth int
	var flags damageOpFlags
	classify := func(start, end int32) {
		for at := start; at < end; at++ {
			switch ops[at].(type) {
			case paint.Damage, paint.ScrollRegion:
				flags |= damageHints
			case paint.BackdropBlur:
				flags |= damageBlur | damageUnsafe
			case paint.Image:
				if _, found := slices.BinarySearch(s.ownedImages, int(at)); !found {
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
		}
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
		s.hintRecords = append(s.hintRecords, index)
	}
}

func (c *Context) incrementalDamage(dam []geom.Rect, ops []paint.Op, inferred bool) ([]geom.Rect, bool) {
	if !c.fp.frameReady {
		return c.fingerprintDamage(dam, ops, inferred)
	}
	return c.damageFromRecords(dam, ops, inferred, true)
}

// addRetainedBlurDamage reads only records that emitted hints or backdrop
// filters. A custom group open across child painters needs the full stack.
func (s *fpState) addRetainedBlurDamage(l *paint.List, scale float32) {
	if !s.frameReady || s.frameFlags&damageUnbounded != 0 {
		addBlurDamage(l, scale)
		return
	}
	var geometry blurDamageGeometry
	for _, index := range s.hintRecords {
		rec := &s.prev[index]
		m := geom.Identity()
		if rec.xfOn {
			m = rec.xf
		}
		geometry.stack = append(geometry.stack[:0], m)
		geometry.scan(l.Ops[rec.a0:rec.a1], scale)
		geometry.scan(l.Ops[rec.b0:rec.b1], scale)
	}
	geometry.stack = append(geometry.stack[:0], geom.Identity())
	geometry.scan(l.Ops[s.paintEnd:], scale)
	geometry.appendDamage(l)
}
