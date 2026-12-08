package buffer

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"
)

// These digests come from running this same test against a77ecf97. Each seed
// hashes the public results of every operation, including history and anchors.
var editDifferentialBaseline = []string{
	"f298ed00cc45a91026392187245f93904fae50001cf9754881842b514b296e61",
	"56d5a9a1d3cc4d04eb61cf0a396581a86af16aec06d914466ec79c5e2e11c1e8",
	"4582f03e214a26b578378e786b18b203987877ab025afed69aa39e3dd7bcc7e8",
	"32aaff75b5cc5cc81463f09dabeeec578b8b5a5b555dcfacc646b5524501429e",
	"1067ffae22ca0b55399cafa75ff4d1f525e14a15b51b1c0e6074a77aaaff2aa4",
	"6cb997e7ec35b7c823d7d0eaefd4a6e1c934904d17e3f5a3fbeaec1d55658c16",
	"92df0cfef11ab03299eb1fab6f94d6c02613f86f9cba6614ae7ad25accdaed07",
	"863e4dcdc553b87bfbbb9e20a29b17e684bc259ca33eefa6610bd798fc1ca455",
}

func TestEditDifferential(t *testing.T) {
	for seed, want := range editDifferentialBaseline {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			got := runEditDifferential(t, uint64(seed))
			if got != want {
				t.Fatalf("digest %s, want %s", got, want)
			}
		})
	}
}

func runEditDifferential(t *testing.T, seed uint64) string {
	t.Helper()
	r := rand.New(rand.NewPCG(seed, 1))
	initial := []string{"", "短行\n😀\r\nlast\r", strings.Repeat("long line 😀\r\n", 200), strings.Repeat("界🚀", 460) + "\r\nend"}
	insertions := []string{"", "x", "字", "😀", "\r\n", "\r", "\n", "界\r\n🧪\n\r", "\x80", "\xf0\x9f", "\x98\x80"}
	var buf *Buffer
	var clock time.Time
	var cursors []Selection
	var anchors []Anchor
	var held []Snapshot
	var heldText []string
	var leafEdges []int
	h := sha256.New()
	var record []byte
	add := func(values ...int) {
		for _, v := range values {
			record = binary.AppendVarint(record, int64(v))
		}
	}
	addText := func(text string) {
		add(len(text))
		record = append(record, text...)
	}
	addSelections := func(sels []Selection, ok bool) {
		if ok {
			add(1)
		} else {
			add(0)
		}
		add(len(sels))
		for _, sel := range sels {
			add(sel.Anchor, sel.Head)
		}
	}
	for i := range 12_500 {
		if i%100 == 0 {
			buf = New(initial[r.IntN(len(initial))])
			buf.Now = func() time.Time { return clock }
			// Probe the initial leaf boundaries even after later edits shift them.
			leafEdges = chunkBounds(buf.Snapshot().String())
			cursors, anchors, held, heldText = nil, nil, nil, nil
		}
		before := buf.Snapshot()
		text := before.String()
		snapOffset := func(off int) int {
			return before.OffsetOf(before.PosOf(clamp(off, 0, len(text))))
		}
		pick := func() int {
			switch r.IntN(6) {
			case 0:
				return 0
			case 1:
				return len(text)
			case 2:
				if len(leafEdges) > 1 {
					return snapOffset(leafEdges[r.IntN(len(leafEdges)-1)] + r.IntN(9) - 4)
				}
			}
			return snapOffset(r.IntN(len(text) + 1))
		}
		if i%11 == 0 {
			off := pick()
			anchors = append(anchors, buf.Anchor(off, Left), buf.Anchor(off, Right))
			held = append(held, before)
			heldText = append(heldText, text)
		}
		clock = clock.Add(time.Duration(r.IntN(400)) * time.Millisecond)
		op := r.IntN(12)
		add(op)
		switch op {
		case 0, 1:
			var ok bool
			_, cursors, ok = buf.Undo()
			addSelections(cursors, ok)
		case 2:
			var ok bool
			_, cursors, ok = buf.Redo()
			addSelections(cursors, ok)
		case 3:
			buf.PushUndoStop()
		case 4:
			_, ok := buf.SetEOL([]string{"\n", "\r\n", "invalid"}[r.IntN(3)], cursors)
			addSelections(nil, ok)
		default:
			start := pick()
			end := start
			if op != 5 {
				end = snapOffset(start + 1 + r.IntN(20))
			}
			if op == 11 && i%2 == 0 {
				// Reach well past a leaf boundary, including whole-file deletes.
				end = max(start, pick())
			}
			insert := insertions[r.IntN(len(insertions))]
			if op == 6 {
				insert = ""
			}
			if op == 10 && i%5 == 0 {
				insert = strings.Repeat("z", 1400)
			}
			edits := []Edit{{Start: start, End: end, Text: insert}}
			if op == 9 {
				// Include same-offset insertions and multi-cursor ranges.
				next := max(end, pick())
				edits = append(edits, Edit{Start: next, End: snapOffset(next + r.IntN(5)), Text: "!\r\n"})
			}
			after := []Selection{{Anchor: start, Head: start + len(insert)}}
			if len(edits) > 1 {
				after = append(after, Selection{Anchor: edits[1].Start, Head: edits[1].Start})
			}
			if i%7 == 0 {
				after = nil
			}
			if _, err := buf.Edit(edits, cursors, after); err != nil {
				t.Fatalf("step %d: edit %v: %v", i, edits, err)
			}
			cursors = after
		}

		s := buf.Snapshot()
		add(int(s.Version()), int(buf.AltVersion()), s.Len(), s.LineCount())
		addText(s.String())
		addText(s.EOL())
		addText(s.TextWithEOL())
		for line := range s.LineCount() {
			add(s.LineStart(line))
			addText(s.Line(line))
		}
		for _, off := range []int{0, s.Len(), s.Len() / 2, r.IntN(s.Len() + 1), r.IntN(s.Len() + 1)} {
			p := s.PosOf(off)
			u := s.UTF16Col(p.Line, p.Col)
			add(s.LineOf(off), p.Line, p.Col, s.OffsetOf(p), u, s.ByteCol(p.Line, u), s.ByteCol(p.Line, u+1))
		}
		for _, a := range anchors {
			add(buf.Resolve(a))
		}
		for j, old := range held {
			if got := old.String(); got != heldText[j] {
				t.Fatalf("step %d: retained snapshot %d changed (%d to %d bytes)", i, j, len(heldText[j]), len(got))
			}
		}
		old, edits := buf.LastChange()
		add(int(old.Version()), len(edits))
		addText(old.String())
		for _, e := range edits {
			add(e.Start, e.End)
			addText(e.Text)
		}
		// Undo may separate invalid UTF-8 fragments that formed a valid rune.
		// Replay the byte ranges directly to include that case.
		replay := old.String()
		for j := len(edits) - 1; j >= 0; j-- {
			e := edits[j]
			replay = replay[:e.Start] + e.Text + replay[e.End:]
		}
		if replay != s.String() {
			t.Fatalf("step %d: LastChange byte replay differs", i)
		}
		h.Write(record)
		record = record[:0]
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}
