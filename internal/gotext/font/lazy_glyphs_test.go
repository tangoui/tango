//go:build !darwin || ios || tango_gotext

package font

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"

	upstream "github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/cff"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
	"golang.org/x/image/font/gofont/goregular"
)

func TestGlyphsDecodedOnDemand(t *testing.T) {
	ld, err := ot.NewLoader(bytes.NewReader(goregular.TTF))
	if err != nil {
		t.Fatal(err)
	}
	fn, err := NewFont(ld)
	if err != nil {
		t.Fatal(err)
	}
	f := NewFace(fn)
	id, _ := f.NominalGlyph('A')
	slot := &fn.glyf.cache.slots[id%glyphCacheSize]
	if _, ok := f.GlyphExtents(id); !ok || slot.key != 0 {
		t.Fatal("static extents should come from the header without decoding contours")
	}
	if outline, ok := f.GlyphDataOutline(id); !ok || len(outline.Segments) == 0 || slot.key != uint32(id)+1 {
		t.Fatal("the first outline request should decode and cache the glyph")
	}
	for other := id + glyphCacheSize; int(other) < fn.nGlyphs; other += glyphCacheSize {
		if len(fn.glyf.glyph(gID(other))) != 0 {
			f.GlyphDataOutline(other)
			if slot.key != uint32(other)+1 {
				t.Fatal("a collision should evict the cached glyph")
			}
			return
		}
	}
	t.Fatal("expected a colliding glyph in Go Regular")
}

func TestLazyGlyphMetricsMatchUpstream(t *testing.T) {
	for _, variable := range []bool{false, true} {
		data := goregular.TTF
		if variable {
			data = variableWithoutHVAR(t)
		}
		ld, err := ot.NewLoader(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		got, err := ParseTTF(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		want, err := upstream.ParseTTF(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		coords := [][]VarCoord{nil}
		if variable {
			if ld.HasTable(ot.MustNewTag("HVAR")) || got.gvar.lazy == nil {
				t.Fatal("requires gvar and no HVAR")
			}
			id, _ := got.NominalGlyph('A')
			base := got.HorizontalAdvance(id)
			got.SetCoords([]VarCoord{16384})
			if got.HorizontalAdvance(id) != base+30 {
				t.Fatal("gvar did not move the right phantom point")
			}
			coords = append(coords, []VarCoord{8192}, []VarCoord{16384})
		}
		for _, coord := range coords {
			got.SetCoords(coord)
			want.SetCoords(coord)
			for id := GID(0); int(id) < got.nGlyphs; id++ {
				gx, gOK := got.GlyphExtents(id)
				wx, wOK := want.GlyphExtents(id)
				if gx != wx || gOK != wOK || got.HorizontalAdvance(id) != want.HorizontalAdvance(id) || got.VerticalAdvance(id) != want.VerticalAdvance(id) {
					t.Fatalf("glyph %d coords %v: metrics differ from upstream", id, coord)
				}
				goOutline, goOK := got.GlyphDataOutline(id)
				upOutline, upOK := want.GlyphDataOutline(id)
				if goOK != upOK || !slices.Equal(goOutline.Segments, upOutline.Segments) {
					t.Fatalf("glyph %d coords %v: outline differs from upstream", id, coord)
				}
			}
		}
	}
}

func TestCFFGlyphCache(t *testing.T) {
	// The same simple contour encoded in each charstring format. CFF2 omits
	// endchar and its Top DICT names a Font DICT INDEX.
	charstring := []byte{239, 139, 21, 139, 239, 239, 139, 139, 39, 5}
	index1 := []byte{0, 1, 1, 1, byte(len(charstring) + 2)}
	data1 := []byte{1, 0, 4, 4, 0, 1, 1, 1, 2, 'A', 0, 1, 1, 1, 3, 160, 17, 0, 0, 0, 0}
	data1 = append(data1, index1...)
	data1 = append(data1, charstring...)
	data1 = append(data1, 14)
	const charstringsOffset = 14
	fdOffset := charstringsOffset + 7 + len(charstring)
	data2 := []byte{2, 0, 5, 0, 5, 139 + charstringsOffset, 17, byte(139 + fdOffset), 12, 36, 0, 0, 0, 0}
	data2 = append(data2, 0, 0, 0, 1, 1, 1, byte(len(charstring)+1))
	data2 = append(data2, charstring...)
	data2 = append(data2, 0, 0, 0, 1, 1, 1, 1)
	cff1, err := cff.Parse(data1)
	if err != nil {
		t.Fatal(err)
	}
	cff2, err := cff.ParseCFF2(data2)
	if err != nil {
		t.Fatal(err)
	}
	for _, font := range []*Font{{cff: cff1, nGlyphs: 1}, {cff2: cff2, nGlyphs: 1}} {
		var want []ot.Segment
		var extents GlyphExtents
		if font.cff2 != nil {
			segments, bounds, err := cff2.LoadGlyph(0, nil)
			if err != nil {
				t.Fatal(err)
			}
			want, extents = segments, bounds.ToExtents()
		} else {
			segments, bounds, err := cff1.LoadGlyph(0)
			if err != nil {
				t.Fatal(err)
			}
			want, extents = segments, bounds.ToExtents()
		}
		f := NewFace(font)
		if got, ok := f.GlyphExtents(0); !ok || got != extents {
			t.Fatalf("cached CFF bounds %v, want %v", got, extents)
		}
		outline, ok := f.GlyphDataOutline(0)
		if len(want) == 0 || !ok || !slices.Equal(want, outline.Segments) || f.cffCache.slots[0].key == 0 {
			t.Fatal("CFF glyph was not decoded and cached")
		}
		outline.Segments[0] = ot.Segment{}
		outline, _ = f.GlyphDataOutline(0)
		if !slices.Equal(want, outline.Segments) {
			t.Fatal("caller changed the cached CFF outline")
		}
		if font.cff2 != nil {
			f.SetCoords([]VarCoord{8192})
			if f.cffCache.slots[0].key != 0 {
				t.Fatal("CFF2 cache survived a coordinate change")
			}
		}
	}
}

// Add one weight axis and a tuple moving the first contour point and right
// phantom point of A. The fixture uses Go Regular and needs no system font.
func variableWithoutHVAR(t *testing.T) []byte {
	t.Helper()
	ld, err := ot.NewLoader(bytes.NewReader(goregular.TTF))
	if err != nil {
		t.Fatal(err)
	}
	fn, err := NewFont(ld)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := fn.NominalGlyph('A')
	g, ok := fn.glyf.decode(gID(id))
	if !ok {
		t.Fatal("could not read A outline")
	}
	phantom := len(g.Data.(tables.SimpleGlyph).Points) + 1
	if phantom > 255 {
		t.Fatal("phantom index exceeds byte encoding")
	}
	put16, put32 := binary.BigEndian.PutUint16, binary.BigEndian.PutUint32
	fvar := make([]byte, 36)
	put16(fvar[0:], 1)
	put16(fvar[4:], 16)
	put16(fvar[6:], 2)
	put16(fvar[8:], 1)
	put16(fvar[10:], 20)
	put16(fvar[14:], 8)
	copy(fvar[16:], "wght")
	put32(fvar[20:], 100<<16)
	put32(fvar[24:], 400<<16)
	put32(fvar[28:], 900<<16)
	put16(fvar[34:], 256)
	dataOffset := 20 + 4*(fn.nGlyphs+1)
	tuple := []byte{0, 1, 0, 10, 0, 8, 0xA0, 0, 0x40, 0, 2, 1, 0, byte(phantom), 1, 20, 30, 0x81}
	gvar := make([]byte, dataOffset, dataOffset+len(tuple))
	put16(gvar[0:], 1)
	put16(gvar[4:], 1)
	put16(gvar[12:], uint16(fn.nGlyphs))
	put16(gvar[14:], 1)
	put32(gvar[16:], uint32(dataOffset))
	for i := int(id) + 1; i <= fn.nGlyphs; i++ {
		put32(gvar[20+i*4:], uint32(len(tuple)))
	}
	gvar = append(gvar, tuple...)
	fontTables := []ot.Table{{Tag: ot.MustNewTag("fvar"), Content: fvar}, {Tag: ot.MustNewTag("gvar"), Content: gvar}}
	for _, tag := range ld.Tables() {
		data, err := ld.RawTable(tag)
		if err != nil {
			t.Fatal(err)
		}
		fontTables = append(fontTables, ot.Table{Tag: tag, Content: data})
	}
	slices.SortFunc(fontTables, func(a, b ot.Table) int { return int(a.Tag) - int(b.Tag) })
	return ot.WriteTTF(fontTables)
}
