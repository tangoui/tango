package terminal

import (
	"time"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/terminal/vt"
)

type viewportGrid struct {
	cols, rows int
	top        int // row within the VT viewport
	rect       geom.Rect
}

func (w *ViewW) overRemoteGrid(s *vt.Screen, r geom.Rect, p geom.Point) bool {
	cols, rows := s.Size()
	return w.remoteGrid(r, cols, rows, s.ViewOffset()).rect.Contains(p)
}

func (w *ViewW) overRemoteMouseGrid(s *vt.Screen, r geom.Rect, p geom.Point) bool {
	if !w.overRemoteGrid(s, r, p) {
		return false
	}
	return int((p.Y-r.Y)/w.vs.m.lineH) >= s.ViewOffset()
}

func (w *ViewW) remoteGrid(r geom.Rect, cols, rows, historyOffset int) viewportGrid {
	m := w.vs.m
	if m.cellW <= 0 || m.lineH <= 0 {
		return viewportGrid{}
	}
	shownCols := min(cols, max(int(r.W/m.cellW), 1))
	shownRows := min(rows, max(int(r.H/m.lineH), 1))
	extra := rows - shownRows
	top := extra - min(w.vs.remotePan, extra)
	if historyOffset > 0 {
		top = 0
	}
	return viewportGrid{cols: shownCols, rows: shownRows, top: top, rect: geom.Rect{
		X: r.X, Y: r.Y, W: min(r.W, float32(shownCols)*m.cellW), H: min(r.H, float32(shownRows)*m.lineH),
	}}
}

// remoteScroll measures the distance back from the live viewport, spanning
// both the cropped active rows and the VT's retained history.
func (w *ViewW) remoteScroll(s *vt.Screen, r geom.Rect) (offset, limit, visible int) {
	cols, rows := s.Size()
	visible = w.remoteGrid(r, cols, rows, s.ViewOffset()).rows
	extra := rows - visible
	if history := s.ViewOffset(); history > 0 {
		return extra + history, extra + s.ScrollbackLen(), visible
	}
	return min(w.vs.remotePan, extra), extra + s.ScrollbackLen(), visible
}

func (w *ViewW) setRemoteScroll(s *vt.Screen, r geom.Rect, offset int) {
	_, limit, visible := w.remoteScroll(s, r)
	_, rows := s.Size()
	extra := rows - visible
	offset = min(max(offset, 0), limit)
	w.vs.remotePan = min(offset, extra)
	s.SetViewOffset(max(offset-extra, 0))
}

func (w *ViewW) toLive(s *vt.Screen) {
	s.SetViewOffset(0)
	w.vs.remotePan = 0
}

func remoteThumb(r geom.Rect, offset, limit, visible int) (geom.Rect, bool) {
	if limit == 0 || visible == 0 {
		return geom.Rect{}, false
	}
	h := min(r.H, max(r.H*float32(visible)/float32(visible+limit), 20))
	top := r.Y + (r.H-h)*float32(limit-offset)/float32(limit)
	return geom.Rect{X: r.Right() - scrollbarWidth, Y: top, W: scrollbarWidth, H: h}, true
}

func (w *ViewW) syncRemoteView(v *vt.Terminal) {
	r := w.t.remote
	vs := w.vs
	if r == nil || vs.remoteGeneration == r.generation {
		return
	}
	vs.remoteGeneration = r.generation
	vs.remotePan = 0
	vs.layoutVersion = v.LayoutVersion()
	vs.evicted = int(v.Screen().Evicted())
	vs.sel.clear()
	vs.bar = barState{}
	vs.searchHits, vs.searchAt = nil, 0
	vs.searchOn, vs.searchQuery, vs.searchCase = false, "", false
	vs.mouseButtons = 0
	vs.linkPress = LinkHit{}
	vs.wheelAcc, vs.wheelHorizontal = 0, 0
	vs.comp, vs.compCur = "", 0
	vs.fastCompose, vs.fastSwallow, vs.fastAwaitText = false, false, false
	vs.blinkStart = time.Time{}
	vs.dmg, vs.needFull = damageRec{}, true
	vs.rowCache = newRowCache(vs.rowCache.maxEntries, vs.rowCache.maxBytes)
	vs.cache.reset()
	vs.a11yText, vs.a11yCursor = "", ""
	vs.a11yVersion, vs.a11yLayout, vs.a11yTop = 0, 0, 0
	w.cancelClipboardApprovals()
}
