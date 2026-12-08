package buffer

import (
	"strings"
	"testing"
	"time"
)

// bigText returns about 100 MB of text in 1,000,000 lines of 100 bytes each
// (99 visible bytes plus the line break eol).
func bigText(eol string) string {
	line := strings.Repeat("0123456789", 10)[:100-len(eol)] + eol
	return strings.Repeat(line, 1_000_000)
}

func BenchmarkInsertIn1MLines(b *testing.B) {
	s := NewSnapshot(bigText("\n"))
	if s.LineCount() != 1_000_001 {
		b.Fatalf("LineCount = %d", s.LineCount())
	}
	mid := s.LineStart(500_000) + 17
	edits := []Edit{{Start: mid, End: mid, Text: "x"}}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := s.Apply(edits); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkNewSnapshot100MB(b *testing.B) {
	text := bigText("\n")
	b.SetBytes(int64(len(text)))
	b.ReportAllocs()
	for b.Loop() {
		NewSnapshot(text)
	}
}

func BenchmarkNewSnapshot100MBCRLF(b *testing.B) {
	text := bigText("\r\n")
	b.SetBytes(int64(len(text)))
	b.ReportAllocs()
	for b.Loop() {
		NewSnapshot(text)
	}
}

func BenchmarkLineQueries1MLines(b *testing.B) {
	s := NewSnapshot(bigText("\n"))
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		i = (i + 7919) % 1_000_000
		_ = s.Line(i)
		_ = s.LineOf(s.LineStart(i) + 5)
	}
}

// BenchmarkReplaceAcrossLeaves exercises the general edit path: a 10 KB
// deletion spanning several leaves plus a pasted line, in a 100 MB document.
func BenchmarkReplaceAcrossLeaves(b *testing.B) {
	s := NewSnapshot(bigText("\n"))
	start := s.LineStart(500_000) + 3
	edits := []Edit{{Start: start, End: start + 10_000, Text: "pasted line\n"}}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := s.Apply(edits); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkLocalEdit(b *testing.B) {
	s := NewSnapshot(strings.Repeat("text with a line break\n", 100_000))
	at := s.LineStart(50_000) + 5
	for _, tc := range []struct {
		name string
		edit Edit
	}{
		{"Delete", Edit{Start: at, End: at + 1}},
		{"Replace", Edit{Start: at, End: at + 4, Text: "界"}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			edits := []Edit{tc.edit}
			b.ReportAllocs()
			for b.Loop() {
				if _, err := s.Apply(edits); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkScatteredLocalEdits(b *testing.B) {
	s := NewSnapshot(strings.Repeat("text with a line break\n", 100_000))
	at := 0
	b.ReportAllocs()
	for b.Loop() {
		at = (at + 7919) % s.Len()
		var err error
		s, err = s.Apply([]Edit{{Start: at, End: at + 1, Text: "z"}})
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkContinuousTyping(b *testing.B) {
	buf := New(mygoCompareLargeText(100_000))
	buf.Now = func() time.Time { return time.Time{} }
	at := buf.Snapshot().Len() / 2
	b.ReportAllocs()
	for b.Loop() {
		before, after := Selection{at, at}, Selection{at + 1, at + 1}
		if _, err := buf.Edit([]Edit{{Start: at, End: at, Text: "x"}}, []Selection{before}, []Selection{after}); err != nil {
			b.Fatal(err)
		}
		at++
	}
}

func TestLocalEditAllocations(t *testing.T) {
	s := NewSnapshot(strings.Repeat("text with a line break\n", 100_000))
	at := s.LineStart(50_000) + 5
	for _, edit := range []Edit{
		{Start: at, End: at, Text: "x"},
		{Start: at, End: at + 1},
		{Start: at, End: at + 4, Text: "界"},
	} {
		allocs := testing.AllocsPerRun(100, func() {
			if _, err := s.Apply([]Edit{edit}); err != nil {
				t.Fatal(err)
			}
		})
		if allocs > 9 {
			t.Errorf("edit %v: %.0f allocations, want at most 9", edit, allocs)
		}
	}
}

func TestManyEditsInOneLeaf(t *testing.T) {
	s := NewSnapshot(strings.Repeat("abc\n", 200))
	edits := make([]Edit, 64)
	for i := range edits {
		at := i * 4
		edits[i] = Edit{Start: at, End: at + 1, Text: "字\r\n"}
	}
	want := strings.Repeat("字\nbc\n", len(edits)) + strings.Repeat("abc\n", 200-len(edits))
	got, err := s.Apply(edits)
	if err != nil || got.String() != want {
		t.Fatalf("batch edit differs: %v", err)
	}
	if s.String() != strings.Repeat("abc\n", 200) {
		t.Fatal("original snapshot changed")
	}
	if n := testing.AllocsPerRun(10, func() { _, _ = s.Apply(edits) }); n > 10 {
		t.Errorf("batch took %.0f allocations, want at most 10", n)
	}
}

func TestManyEditsOverflowLeaf(t *testing.T) {
	const original = "\n"
	s := NewSnapshot(original)
	piece := strings.Repeat("界", 20) + "\r\n"
	edits := make([]Edit, 80)
	for i := range edits {
		edits[i] = Edit{Text: piece}
	}
	got, err := s.Apply(edits)
	want := strings.Repeat(strings.ReplaceAll(piece, "\r\n", "\n"), len(edits)) + original
	if err != nil || got.String() != want {
		t.Fatalf("batch at one offset differs: %v", err)
	}
	checkInvariants(t, got)
}
