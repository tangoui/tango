package vt

import (
	"hash/fnv"
	"slices"
)

// Snapshot is an immutable copy of the terminal state needed by a view. Its
// slices are owned by the snapshot and remain valid until Release.
type Snapshot struct {
	Version          uint64
	LayoutVersion    uint64
	Modes            Modes
	Cols, Height     int
	ViewOffsetN      int
	EvictedN         uint64
	Scrollback       int
	CursorX, CursorY int
	CursorVisible    bool
	CursorStyle      CursorStyle
	Title            string
	Colors           *Colors // immutable OSC overrides, nil before the first update
	StyleGeneration  uint64
	StylesData       []Style
	Rows             []SnapshotRow
	rowIndex         map[uint64]int
	styles           StyleTable
	released         bool
}

// SnapshotRow is a copied viewport row. ID remains stable while the same
// scrollback line is retained; Version changes when its content changes.
type SnapshotRow struct {
	ID        uint64
	Version   uint64
	Cells     []Cell
	Wrapped   bool
	Size      RowSize
	Combining []SnapshotCombining
	line      Line
}

// SnapshotCombining stores combining marks for one cell.
type SnapshotCombining struct {
	Column int
	Runes  []rune
}

// Snapshot returns a read-only copy of the current terminal state. The
// caller serializes it with Terminal.Write, Resize and other state reads.
func (t *Terminal) Snapshot() Snapshot {
	if t.synchronized != nil {
		return *t.synchronized
	}
	s := t.s
	if t.snapshot != nil && t.snapTGen == t.generation && t.snapSGen == s.generation {
		return *t.snapshot
	}
	cols, rows := s.Size()
	x, y, visible := t.Cursor()
	styleGen := uint64(s.styles.gen)<<32 | uint64(len(s.styles.styles))
	out := Snapshot{
		Version:         t.generation,
		LayoutVersion:   t.layoutVersion,
		Modes:           t.modes,
		Cols:            cols,
		Height:          rows,
		ViewOffsetN:     s.ViewOffset(),
		EvictedN:        s.Evicted(),
		Scrollback:      s.ScrollbackLen(),
		CursorX:         x,
		CursorY:         y,
		CursorVisible:   visible,
		CursorStyle:     t.cursorStyle,
		Title:           t.Title(),
		Colors:          t.colorOverrides,
		StyleGeneration: styleGen,
		Rows:            make([]SnapshotRow, rows),
		rowIndex:        make(map[uint64]int, rows),
	}
	prev := t.snapshot
	reuse := prev != nil && prev.LayoutVersion == out.LayoutVersion && prev.StyleGeneration == styleGen
	if reuse {
		out.StylesData = prev.StylesData
		out.styles = prev.styles
	} else {
		out.StylesData = append([]Style(nil), s.styles.styles...)
		out.styles = StyleTable{styles: append([]Style(nil), s.styles.styles...), gen: s.styles.gen}
	}
	for y := range rows {
		line := s.ViewLine(y)
		abs := s.sbLen - s.offset + y
		id := s.dropped + uint64(abs)
		if t.modes.AlternateScreen {
			id |= 1 << 63
		}
		reused := false
		if reuse {
			if i, ok := prev.rowIndex[id]; ok && snapshotLineEqual(line, prev.Rows[i]) {
				out.Rows[y] = prev.Rows[i]
				reused = true
			}
		}
		if !reused {
			row := snapshotRow(line, id)
			out.Rows[y] = row
		}
		out.rowIndex[id] = y
	}
	t.snapshot = &out
	t.snapTGen, t.snapSGen = t.generation, s.generation
	return out
}

func (t *Terminal) startSynchronizedOutput() {
	if t.modes.SyncOutput {
		return
	}
	// A batch may already have drawn output before this sequence.
	t.generation++
	snap := t.Snapshot()
	t.synchronized = &snap
	t.modes.SyncOutput = true
}

// EndSynchronizedOutput publishes any synchronized updates immediately.
// A host may call it on a watchdog timeout or when the connection ends.
func (t *Terminal) EndSynchronizedOutput() {
	if !t.modes.SyncOutput {
		return
	}
	t.modes.SyncOutput = false
	t.synchronized = nil
	t.generation++
	t.markAll()
}

func snapshotRow(line *Line, id uint64) SnapshotRow {
	row := SnapshotRow{
		ID:      id,
		Cells:   append([]Cell(nil), line.Cells...),
		Wrapped: line.Wrapped,
		Size:    line.Size,
	}
	row.line = Line{Cells: append([]Cell(nil), line.Cells...), Wrapped: line.Wrapped, Size: line.Size}
	for x, c := range line.Cells {
		if c.Rune == 0 {
			continue
		}
		marks := line.Combining(x)
		if len(marks) > 0 {
			copied := append([]rune(nil), marks...)
			row.Combining = append(row.Combining, SnapshotCombining{Column: x, Runes: copied})
			row.line.comb = append(row.line.comb, combMarks{x: x, r: append([]rune(nil), marks...)})
		}
	}
	row.Version = snapshotRowVersion(row)
	return row
}

func snapshotLineEqual(line *Line, row SnapshotRow) bool {
	if line.Wrapped != row.Wrapped || line.Size != row.Size || len(line.Cells) != len(row.Cells) {
		return false
	}
	for i := range line.Cells {
		if line.Cells[i] != row.Cells[i] {
			return false
		}
	}
	return slices.EqualFunc(line.comb, row.Combining, func(a combMarks, b SnapshotCombining) bool {
		return a.x == b.Column && slices.Equal(a.r, b.Runes)
	})
}

// Size returns the copied viewport dimensions.
func (s *Snapshot) Size() (cols, rows int) { return s.Cols, s.Height }
func (s *Snapshot) ScrollbackLen() int     { return s.Scrollback }
func (s *Snapshot) ViewOffset() int        { return s.ViewOffsetN }
func (s *Snapshot) Evicted() uint64        { return s.EvictedN }
func (s *Snapshot) ViewLine(y int) *Line   { return &s.Rows[y].line }
func (s *Snapshot) Styles() *StyleTable    { return &s.styles }

// Release is retained for callers that own a snapshot value. Snapshot data
// is immutable and the terminal keeps the latest version for reuse; old
// values are reclaimed normally when no caller references them.
func (s *Snapshot) Release() {}

func snapshotRowVersion(row SnapshotRow) uint64 {
	h := fnv.New64a()
	if row.Size != RowSingle {
		_, _ = h.Write([]byte{byte(row.Size)})
	}
	for _, c := range row.Cells {
		_, _ = h.Write([]byte{byte(c.Rune), byte(c.Rune >> 8), byte(c.Rune >> 16), byte(c.Rune >> 24), byte(c.Style), byte(c.Style >> 8), c.Width})
	}
	for _, m := range row.Combining {
		_, _ = h.Write([]byte{byte(m.Column), byte(m.Column >> 8)})
		for _, r := range m.Runes {
			_, _ = h.Write([]byte{byte(r), byte(r >> 8), byte(r >> 16), byte(r >> 24)})
		}
	}
	if row.Wrapped {
		_, _ = h.Write([]byte{1})
	}
	return h.Sum64()
}
