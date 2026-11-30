package terminal

import "github.com/tangoui/tango/ui/terminal/vt"

type promptNavigation struct {
	valid            bool
	layout, top, row uint64
	column           int
}

// JumpToPreviousPrompt scrolls to the previous retained prompt on the primary
// screen and reports whether it found one.
func (t *Terminal) JumpToPreviousPrompt() bool { return t.jumpPrompt(false) }

// JumpToNextPrompt scrolls to the next retained prompt on the primary screen
// and reports whether it found one.
func (t *Terminal) JumpToNextPrompt() bool { return t.jumpPrompt(true) }

func (t *Terminal) jumpPrompt(next bool) bool {
	v := t.Lock()
	if v.Modes().AlternateScreen {
		t.prompt.valid = false
		t.Unlock()
		return false
	}
	s := v.Screen()
	base := s.Evicted()
	top := base + uint64(s.ScrollbackLen()-s.ViewOffset())
	row, col := top, 0
	if t.prompt.valid && t.prompt.layout == v.LayoutVersion() && t.prompt.top == top && t.prompt.row >= base {
		row, col = t.prompt.row, t.prompt.column
	} else if s.ViewOffset() == 0 {
		x, y, _ := v.Cursor()
		row, col = top+uint64(y), x
	}
	var found vt.PromptMark
	ok := false
	for _, mark := range v.PromptMarks() {
		markRow := base + uint64(mark.Row)
		if next {
			if markRow > row || markRow == row && mark.Column > col {
				found, ok = mark, true
				break
			}
		} else if markRow < row || markRow == row && mark.Column < col {
			found, ok = mark, true
		} else {
			break
		}
	}
	if !ok {
		t.Unlock()
		return false
	}
	s.SetViewOffset(s.ScrollbackLen() - found.Row)
	t.prompt = promptNavigation{
		valid: true, layout: v.LayoutVersion(), top: base + uint64(s.ScrollbackLen()-s.ViewOffset()),
		row: base + uint64(found.Row), column: found.Column,
	}
	invalidate := t.invalidate
	t.Unlock()
	if invalidate != nil {
		invalidate()
	}
	return true
}
