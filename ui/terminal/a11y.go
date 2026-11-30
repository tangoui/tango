package terminal

import (
	"strings"
	"unicode/utf8"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/terminal/vt"
)

// AnnounceOutput controls polite screen-reader announcements of visible
// terminal output. Announcements are enabled by default.
func (w *ViewW) AnnounceOutput(enabled bool) *ViewW {
	w.quietOutput = !enabled
	return w
}

func (w *ViewW) updateAccessibility(s *vt.Snapshot, top, rows, cols int) {
	vs := w.vs
	previous := vs.a11yText
	fullText := snapshotTextGrid(s, top, rows, cols)
	vs.a11yText = fullText
	cursorRow := s.CursorY + s.ViewOffset()
	vs.a11yCursor = ""
	if cursorRow >= top && cursorRow < top+rows && s.CursorX < cols {
		var line strings.Builder
		appendLineText(&line, s.ViewLine(cursorRow), cols)
		vs.a11yCursor = "Cursor line: " + strings.TrimRight(line.String(), " ")
	}
	if !w.quietOutput && vs.a11yVersion != s.Version && s.ViewOffset() == 0 &&
		vs.a11yLayout == s.LayoutVersion && fullText != previous {
		n := 0
		for n < len(previous) && n < len(fullText) && previous[n] == fullText[n] {
			n++
		}
		for n > 0 && n < len(fullText) && !utf8.RuneStart(fullText[n]) {
			n--
		}
		if s.Evicted()+uint64(s.ScrollbackLen()) > vs.a11yTop && n == 0 {
			// Under a full-screen scroll, omit the lines still on-screen
			// from the previous frame.
			for _, line := range strings.Split(previous, "\n") {
				if line == "" {
					continue
				}
				if prefix, found := strings.CutPrefix(fullText, line+"\n"); found {
					n = len(fullText) - len(prefix)
					break
				}
			}
		}
		message := strings.TrimSpace(fullText[n:])
		if len(message) > 1024 {
			end := 1024
			for !utf8.RuneStart(message[end]) {
				end--
			}
			message = message[:end]
		}
		w.c.Announce(message, a11y.LivePolite)
	}
	vs.a11yVersion, vs.a11yLayout = s.Version, s.LayoutVersion
	vs.a11yTop = s.Evicted() + uint64(s.ScrollbackLen()-s.ViewOffset())
}

func appendLineText(out *strings.Builder, line *vt.Line, cols int) {
	for x, c := range line.Cells {
		if x >= cols {
			break
		}
		if c.Width == 0 {
			continue
		}
		appendCellText(out, line, x)
	}
}
