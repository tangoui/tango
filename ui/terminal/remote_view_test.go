package terminal

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/terminal/vt"
)

type remoteViewRig struct {
	d    *ui.Driver
	view *ViewW
	term *Terminal
	conn *testRemoteConn
}

func newRemoteViewRig(t *testing.T, width, height float32, onLink func(string)) *remoteViewRig {
	t.Helper()
	g := &remoteViewRig{conn: newTestRemoteConn()}
	g.term, _ = remoteTerminalForTest(t, g.conn, RemoteOptions{})
	g.d = ui.NewDriver(func(c *ui.Context) {
		g.view = View(c, g.term).OnOpenLink(onLink)
	}, ui.DriverOptions{Width: width, Height: height, Accessibility: true})
	g.d.Settle()
	return g
}

func (g *remoteViewRig) start(t *testing.T, cols, rows int, output string) {
	t.Helper()
	g.conn.update(Update{Kind: UpdateStart, Cols: cols, Rows: rows})
	g.conn.update(Update{Kind: UpdateOutput}, []byte(output))
	g.conn.flush(t)
	g.d.Frame()
}

func (g *remoteViewRig) point(x, y float32) geom.Point {
	r, m := g.view.Box().Rect(), g.view.vs.m
	return geom.Pt(r.X+x*m.cellW, r.Y+y*m.lineH)
}

func TestRemoteAuxKeyReturnsToLiveView(t *testing.T) {
	g := newRemoteViewRig(t, 160, 100, nil)
	g.start(t, 60, 20, "")
	g.d.Scroll(g.point(1.2, 0.2), -1000)
	before, ok := g.view.CellAt(g.point(0.25, 0.25))
	liveRow := 20 - g.view.vs.rows
	if !ok || before.Row >= liveRow {
		t.Fatalf("scroll did not reveal earlier rows: %+v, %v", before, ok)
	}
	ctrl := false
	g.view.vs.auxCtrl = &ctrl
	g.view.sendAuxKey(input.KeyUp)
	after, ok := g.view.CellAt(g.point(0.25, 0.25))
	if !ok || after.Row != liveRow {
		t.Fatalf("top visible cell after auxiliary key = %+v, %v; want row %d", after, ok, liveRow)
	}
}

func TestRemoteViewClipAndLetterbox(t *testing.T) {
	g := newRemoteViewRig(t, 160, 100, nil)
	g.start(t, 60, 20, "\x1b[1;1Hhidden row\x1b[20;1Hlast row\x1b[20;42Hhidden column")
	cols, rows := g.view.vs.cols, g.view.vs.rows
	cell, ok := g.view.CellAt(g.point(0.25, 0.25))
	if !ok || cell != (CellPosition{Row: 20 - rows, Column: 0}) {
		t.Fatalf("top visible cell = %+v, %v, view %dx%d", cell, ok, cols, rows)
	}
	node, ok := g.d.A11yFind(a11y.RoleTextbox, "Terminal")
	if !ok || strings.TrimLeft(node.Value, "\n") != "last row" || node.Description != "" {
		t.Fatalf("cropped accessibility node = %+v", node)
	}
	g.d.Resize(240, 130)
	g.d.Frame()
	snap := g.term.Snapshot()
	if width, height := snap.Size(); width != 60 || height != 20 {
		t.Fatalf("view resize changed authoritative grid to %dx%d", width, height)
	}
	g.start(t, 6, 2, "\x1b[41mabcdef\r\nghi")
	frame := g.d.Frame()
	at := func(x, y float32) [4]uint8 {
		p := g.point(x, y)
		c := frame.RGBAAt(int(p.X), int(p.Y))
		return [4]uint8{c.R, c.G, c.B, c.A}
	}
	if at(5.1, 0.1) == at(6.5, 0.1) || at(6.5, 0.1) != at(0.1, 2.5) {
		t.Fatal("colored grid and right/bottom letterbox were not painted distinctly")
	}
	for _, p := range []geom.Point{g.point(6.2, 0.1), g.point(0.1, 2.2)} {
		if _, ok := g.view.CellAt(p); ok {
			t.Fatalf("letterbox point %v resolved to a cell", p)
		}
	}
}

func TestRemoteViewSelectionMouseAndSearch(t *testing.T) {
	var opened string
	g := newRemoteViewRig(t, 180, 100, func(link string) { opened = link })
	const url = "https://example.test/remote"
	g.start(t, 55, 20, "\x1b[1;1Hneedle\x1b[20;1H\x1b]8;;"+url+"\x07界link\x1b]8;;\x07")
	lastY := float32(g.view.vs.rows) - 0.5
	linkPoint := g.point(1.25, lastY)
	if p, ok := g.view.CellAt(linkPoint); !ok || p != (CellPosition{Row: 19, Column: 0}) {
		t.Fatalf("wide cell on cropped row = %+v, %v", p, ok)
	}
	if hit, ok := g.view.LinkAt(linkPoint); !ok || hit.Target != url {
		t.Fatalf("link hit = %+v, %v", hit, ok)
	}
	mod := input.ModCtrl
	if isMac {
		mod = input.ModMeta
	}
	g.d.Inject(input.Pointer{Kind: input.Press, Pos: linkPoint, Mods: mod})
	g.d.Inject(input.Pointer{Kind: input.Release, Pos: linkPoint, Mods: mod})
	g.d.Frame()
	if opened != url {
		t.Fatalf("shortcut click opened %q", opened)
	}
	g.d.Drag(g.point(0.1, lastY), g.point(6.1, lastY))
	if got := g.view.SelectedText(); got != "界link" {
		t.Fatalf("selected %q", got)
	}
	g.view.CopySelection()
	if got := g.d.Clipboard(); got != "界link" {
		t.Fatalf("clipboard = %q", got)
	}
	if n, i := g.view.Search("needle", false); n != 1 || i != 1 {
		t.Fatalf("search returned %d, %d", n, i)
	}
	if p, ok := g.view.CellAt(g.point(0.2, 0.2)); !ok || p.Row != 0 {
		t.Fatalf("search did not reveal the active row: %+v %v", p, ok)
	}
	g.d.Scroll(g.point(1.2, 0.2), 1000)
	g.conn.update(Update{Kind: UpdateOutput}, []byte("\x1b[?1;1002;1004;1006;2004h"))
	g.conn.flush(t)
	g.d.Frame()
	g.d.Click(g.point(0.25, lastY))
	g.d.Inject(input.WindowFocus{Focused: false})
	g.d.Settle()
	g.d.Inject(input.WindowFocus{Focused: true})
	g.d.Settle()
	g.d.Key(input.KeyUp, 0)
	g.d.SetClipboard("pasted")
	g.d.Key(input.KeyV, copyMods())
	defer func() {
		if t.Failed() {
			g.conn.mu.Lock()
			t.Logf("remote input = %q", g.conn.written.String())
			g.conn.mu.Unlock()
		}
	}()
	waitFor(t, time.Second, "remote view writes", func() bool {
		g.conn.mu.Lock()
		defer g.conn.mu.Unlock()
		wire := g.conn.written.String()
		return strings.Contains(wire, "\x1b[<0;1;20M") && strings.Contains(wire, "\x1b[<0;1;20m") &&
			strings.Contains(wire, "\x1b[I") && strings.Contains(wire, "\x1b[O") &&
			strings.Contains(wire, "\x1bOA") && strings.Contains(wire, "\x1b[200~pasted\x1b[201~")
	})
	g.start(t, 4, 2, "\x1b[?1002;1006h")
	g.conn.mu.Lock()
	before := g.conn.written.String()
	g.conn.mu.Unlock()
	g.d.Click(g.point(7, 1))
	g.d.Scroll(g.point(1, 4), 50)
	g.d.Frame()
	g.conn.mu.Lock()
	after := g.conn.written.String()
	g.conn.mu.Unlock()
	if after != before {
		t.Fatalf("letterbox generated mouse reports %q", after[len(before):])
	}
}

func TestRemoteViewHistoryAndPixelMouse(t *testing.T) {
	g := newRemoteViewRig(t, 180, 100, nil)
	g.start(t, 30, 20, strings.Repeat("line\r\n", 22))
	m := g.view.vs.m
	lastY := float32(g.view.vs.rows) - 0.5
	p := g.point(1.25, lastY)
	g.d.Scroll(p, -m.lineH)
	if cell, ok := g.view.CellAt(p); !ok || cell.Row != 21 {
		t.Fatalf("active crop scroll mapped to %+v, %v", cell, ok)
	}
	g.d.Scroll(p, -100*m.lineH)
	if cell, ok := g.view.CellAt(g.point(0.5, 0.5)); !ok || cell.Row != 0 {
		t.Fatalf("history scroll mapped to %+v, %v", cell, ok)
	}
	g.d.Scroll(p, 100*m.lineH)
	g.conn.update(Update{Kind: UpdateOutput}, []byte("\x1b[?1002;1016h"))
	g.conn.flush(t)
	g.d.Frame()
	g.d.Click(p)
	x := int(1.25*m.cellW*m.scale) + 1
	y := int(19.5*m.lineH*m.scale) + 1
	want := fmt.Sprintf("\x1b[<0;%d;%dM\x1b[<0;%d;%dm", x, y, x, y)
	waitFor(t, time.Second, "pixel mouse reports in daemon coordinates", func() bool {
		g.conn.mu.Lock()
		defer g.conn.mu.Unlock()
		return g.conn.written.String() == want
	})
	g.conn.update(Update{Kind: UpdateResize, Cols: 30, Rows: 20, WidthPx: 300, HeightPx: 400})
	g.conn.flush(t)
	g.d.Frame()
	g.d.Click(p)
	// Each authoritative cell is 10×20 physical pixels.
	want += "\x1b[<0;13;391M\x1b[<0;13;391m"
	waitFor(t, time.Second, "pixel reports scaled to the daemon's pixel size", func() bool {
		g.conn.mu.Lock()
		defer g.conn.mu.Unlock()
		return g.conn.written.String() == want
	})
}

func TestRemoteViewReconnectClearsState(t *testing.T) {
	g := newRemoteViewRig(t, 200, 100, nil)
	g.start(t, 7, 3, "old")
	if n, _ := g.view.Search("old", false); n != 1 || g.view.SelectedText() != "old" {
		t.Fatal("initial search or selection failed")
	}
	id := g.view.Box().ID()
	g.conn.update(Update{Kind: UpdateStart, Cols: 7, Rows: 3})
	g.conn.update(Update{Kind: UpdateOutput}, []byte("new"))
	g.conn.flush(t)
	if _, ok := g.view.Selection(); ok || g.view.SelectedText() != "" {
		t.Fatal("selection survived stream replacement")
	}
	if n, _ := g.view.SearchInfo(); n != 0 {
		t.Fatalf("old search retained %d matches", n)
	}
	g.d.Frame()
	if node, ok := g.d.A11yFind(a11y.RoleTextbox, "Terminal"); !ok || node.Value != "new" || g.view.Box().ID() != id {
		t.Fatalf("same view did not paint the new stream: %+v", node)
	}
}

func TestRemoteViewDropsClipboardApprovalDuringReconnect(t *testing.T) {
	conn := newTestRemoteConn()
	term, err := NewRemote(Options{
		Conn: conn, ClipboardWrite: ClipboardAsk,
		OnClipboardRequest: func(_ vt.ClipboardRequest, decide func(bool)) {
			conn.update(Update{Kind: UpdateStart, Cols: 10, Rows: 3})
			conn.flush(t)
			decide(true)
		},
	}, RemoteOptions{AllowReplies: true})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	d := ui.NewDriver(func(c *ui.Context) { View(c, term) }, ui.DriverOptions{Width: 200, Height: 100})
	d.SetClipboard("local")
	d.Settle()
	conn.update(Update{Kind: UpdateStart, Cols: 10, Rows: 3})
	conn.update(Update{Kind: UpdateOutput}, []byte("\x1b]52;c;c3RhbGU=\x07"))
	conn.flush(t)
	d.Settle()
	if got := d.Clipboard(); got != "local" {
		t.Fatalf("old stream replaced the clipboard with %q", got)
	}
}
