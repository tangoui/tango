package main

import (
	"fmt"
	"math"
	"unicode/utf8"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/ime"
	"github.com/tangoui/tango/sys/screen"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/theme"
	"github.com/tangoui/tango/uihost"
)

// IME callbacks and this window's page run on the app's main thread.
type candidateWindow struct {
	app     *tango.App
	surface *tango.Surface
	runner  *ui.Runner
	theme   *theme.Theme
	current *candidateList
}

type candidateList struct {
	session *ime.Session
	words   []string
}

func newCandidateWindow(app *tango.App) (*candidateWindow, error) {
	th := theme.AntDesign()
	th.BgLayout = theme.Color{} // The corners outside the panel are transparent.
	w := &candidateWindow{app: app, theme: th}
	r, s, err := uihost.Open(app, uihost.Options{Surface: tango.SurfaceOptions{
		Title: "Tango Pinyin Candidates", Kind: tango.KindOverlay, Hidden: true, Auxiliary: true,
		Width: int(th.ControlHeight), Height: int(th.ControlHeight),
		Appearance: tango.Appearance{Transparent: true},
	}}, w.page, ui.RunnerOptions{Theme: th})
	if err != nil {
		return nil, err
	}
	w.surface, w.runner = s, r
	return w, nil
}

func (w *candidateWindow) page(c *ui.Context) {
	list := w.current
	if list == nil {
		return
	}
	th := c.Theme
	ui.Row(c, func() {
		for i, word := range list.words {
			label := fmt.Sprintf("%d  %s", i+1, word)
			if ui.Button(c, label).Text().Small().Clicked() {
				w.app.Post(func() {
					if w.current == list {
						list.session.SelectCandidate(i)
					}
				})
			}
		}
	}, layout.Fill(), layout.Middle(), layout.Pad(th.PaddingXS), layout.Gap(th.PaddingXXS)).
		Bg(th.BgElevated).Radius(th.RadiusLG)
}

func (w *candidateWindow) show(s *ime.Session, caret tango.Rect, words []string) {
	if caret.Height <= 0 {
		w.dismiss()
		return
	}
	display, err := screen.At(w.app, caret.X, caret.Y)
	if err != nil {
		w.dismiss()
		return
	}
	words = words[:min(len(words), 9)]
	th := w.theme
	width := 2*th.PaddingXS + float32(len(words)-1)*th.PaddingXXS
	for _, word := range words {
		// Leave a full em per CJK glyph, plus room for the number and button padding.
		width += float32(utf8.RuneCountInString(word)+2)*th.FontSize + 2*th.PaddingXS
	}
	height := th.ControlHeightSM + 2*th.PaddingXS
	bounds := candidateBounds(caret, int(math.Ceil(float64(width))), int(height), display.WorkArea)
	w.current = &candidateList{session: s, words: words}
	w.surface.SetBounds(bounds)
	w.surface.Show()
	// Redraw the native candidate panel after the host shows it.
	w.runner.Invalidate()
}

// warmWords fill the off-screen warm-up list: CJK text, as real
// candidates are, so the font the panel needs is loaded too.
var warmWords = []string{"你", "泥", "尼", "拟", "逆"}

// warm shows the panel once off screen. The first frame of the panel and
// the CJK font load cost more than the bridge's key deadline on some
// machines (CPU drawing); paid during the first composition, they made
// the next key time out and the bridge reconnect, so those keys typed
// raw letters. The returned func hides the panel unless real candidates
// have replaced the warm-up list by then.
func (w *candidateWindow) warm() (done func()) {
	list := &candidateList{words: warmWords}
	th := w.theme
	width := 2*th.PaddingXS + float32(len(warmWords)-1)*th.PaddingXXS
	for _, word := range warmWords {
		width += float32(utf8.RuneCountInString(word)+2)*th.FontSize + 2*th.PaddingXS
	}
	height := int(th.ControlHeightSM + 2*th.PaddingXS)
	w.current = list
	w.surface.SetBounds(tango.Rect{X: -32000, Y: -32000, Width: int(math.Ceil(float64(width))), Height: height})
	w.surface.Show()
	if w.runner != nil {
		// Redraw the native candidate panel after the host shows it.
		w.runner.Invalidate()
	}
	return func() {
		if w.current == list {
			w.dismiss()
		}
	}
}

func (w *candidateWindow) hide(s *ime.Session) {
	if w != nil && w.current != nil && w.current.session == s {
		w.dismiss()
	}
}

func (w *candidateWindow) dismiss() {
	w.current = nil
	w.surface.Hide()
}

func candidateBounds(caret tango.Rect, w, h int, work tango.Rect) tango.Rect {
	const gap = 4
	w = min(w, work.Width)
	h = min(h, work.Height)
	x := min(max(caret.X, work.X), work.X+work.Width-w)
	y := caret.Y + caret.Height + gap
	if y+h > work.Y+work.Height {
		y = caret.Y - gap - h
	}
	y = min(max(y, work.Y), work.Y+work.Height-h)
	return tango.Rect{X: x, Y: y, Width: w, Height: h}
}
