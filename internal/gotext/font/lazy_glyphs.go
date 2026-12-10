//go:build !darwin || ios || tango_gotext

// SPDX-License-Identifier: BSD-3-Clause

package font

import (
	"encoding/binary"
	"sync"

	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
)

// glyphData owns the raw table and its validated glyph offsets.
type glyphData struct {
	raw     []byte
	offsets []uint32
}

func newGlyphData(raw []byte, offsets []uint32) (glyphData, bool) {
	var previous uint32
	for _, offset := range offsets {
		if offset < previous || uint64(offset) > uint64(len(raw)) {
			return glyphData{}, false
		}
		previous = offset
	}
	return glyphData{raw, offsets}, true
}

func (d glyphData) glyph(id gID) []byte {
	return d.raw[d.offsets[id]:d.offsets[int(id)+1]]
}

// A bounded direct-mapped cache for immutable decoded glyph data. The font
// is shared by shaping and rasterization and by all faces of one TTC index.
const glyphCacheSize = 128

type glyphCache[T any] struct {
	mu    sync.Mutex
	slots [glyphCacheSize]struct {
		key   uint32 // glyph ID + 1, zero marks an unused slot
		value T
		ok    bool
	}
}

func (c *glyphCache[T]) get(id, key uint32, decode func() (T, bool)) (T, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	slot := &c.slots[int(id)%len(c.slots)]
	if slot.key != key {
		slot.value, slot.ok = decode()
		slot.key = key
	}
	return slot.value, slot.ok
}

type glyfTable struct {
	glyphData
	cache glyphCache[tables.Glyph]
}

func newGlyf(raw []byte, offsets []uint32) *glyfTable {
	d, ok := newGlyphData(raw, offsets)
	if !ok {
		return nil
	}
	return &glyfTable{glyphData: d}
}

func (g *glyfTable) contains(id gID) bool {
	return g != nil && int(id)+1 < len(g.offsets)
}

type cffGlyph struct {
	segments []ot.Segment
	extents  GlyphExtents
	err      error
}

// CFF indexes already reference raw charstrings. Cache the interpreter's
// result by glyph, using a separate namespace for CFF2's instance outlines.
func (f *Face) decodeCFF(id gID, variable bool) cffGlyph {
	key := uint32(id) * 2
	if variable {
		if f.cff2 == nil {
			return cffGlyph{err: errNoCFF2Table}
		}
		key++
	} else if f.cff == nil {
		return cffGlyph{err: errNoCFFTable}
	}
	decode := func() (cffGlyph, bool) {
		if variable {
			segments, bounds, err := f.cff2.LoadGlyph(id, f.coords)
			return cffGlyph{segments, bounds.ToExtents(), err}, err == nil
		}
		segments, bounds, err := f.cff.LoadGlyph(id)
		return cffGlyph{segments, bounds.ToExtents(), err}, err == nil
	}
	if f.cffCache == nil {
		value, _ := decode()
		return value
	}
	// The two table formats rarely coexist, so use every slot for either one.
	value, _ := f.cffCache.get(uint32(id), key+1, decode)
	return value
}

func (g *glyfTable) decode(id gID) (tables.Glyph, bool) {
	raw := g.glyph(id)
	if len(raw) == 0 {
		return tables.Glyph{}, true
	}
	return g.cache.get(uint32(id), uint32(id)+1, func() (tables.Glyph, bool) {
		glyph, _, err := tables.ParseGlyph(raw)
		return glyph, err == nil
	})
}

func (g *glyfTable) bounds(id gID) (tables.Glyph, bool) {
	raw := g.glyph(id)
	if len(raw) == 0 {
		return tables.Glyph{}, true
	}
	if len(raw) < 10 {
		return tables.Glyph{}, false
	}
	return tables.Glyph{
		XMin: int16(binary.BigEndian.Uint16(raw[2:4])),
		YMin: int16(binary.BigEndian.Uint16(raw[4:6])),
		XMax: int16(binary.BigEndian.Uint16(raw[6:8])),
		YMax: int16(binary.BigEndian.Uint16(raw[8:10])),
	}, true
}
