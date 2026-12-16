package terminal

import (
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/terminal/vt"
)

func (w *ViewW) mouseEvent(action vt.MouseAction, p geom.Point, mods input.Modifiers, r geom.Rect, v *vt.Terminal) vt.MouseEvent {
	cols, rows := v.Screen().Size()
	width, height := w.vs.m.cellW, w.vs.m.lineH
	x := min(max(p.X-r.X, 0), float32(cols)*width-0.01)
	y := min(max(p.Y-r.Y, 0), float32(rows)*height-0.01)
	scale := w.vs.m.scale
	pixelX, pixelY := int(x*scale), int(y*scale)
	if remote := w.t.remote; remote != nil {
		history := v.Screen().ViewOffset()
		grid := w.remoteGrid(r, cols, rows, history)
		x = min(max(p.X-r.X, 0), max(grid.rect.W-0.01, 0))
		y = min(max(p.Y-r.Y, 0), max(grid.rect.H-0.01, 0))
		y = max(y+float32(grid.top-history)*height, 0)
		pixelX, pixelY = int(x*scale), int(y*scale)
		if remote.widthPx > 0 {
			pixelX = int(float64(x) * float64(remote.widthPx) / (float64(cols) * float64(width)))
		}
		if remote.heightPx > 0 {
			pixelY = int(float64(y) * float64(remote.heightPx) / (float64(rows) * float64(height)))
		}
	}
	return vt.MouseEvent{
		Action: action, Modifiers: mods,
		Col: int(x / width), Row: int(y / height), PixelX: pixelX, PixelY: pixelY,
	}
}

func (w *ViewW) reportMouse(v *vt.Terminal, p pending, r geom.Rect, out []effect) []effect {
	vs, modes := w.vs, v.Modes()
	if modes.MouseTracking == vt.MouseTrackingOff {
		vs.mouseButtons = 0
		return out
	}
	for _, pointer := range p.pointers {
		if pointer.Source != input.SourceMouse {
			continue
		}
		inside := r.Contains(pointer.Pos)
		if w.t.remote != nil {
			inside = w.overRemoteMouseGrid(v.Screen(), r, pointer.Pos)
		}
		switch pointer.Kind {
		case input.Press:
			if !inside || pointer.Mods.Has(input.ModShift) || !(w.ia.Hovered() || p.press || w.ia.Focused()) {
				continue
			}
			vs.mouseButtons |= 1 << pointer.Button
			event := w.mouseEvent(vt.MousePress, pointer.Pos, pointer.Mods, r, v)
			event.Button = pointer.Button
			out = appendMouse(out, event, modes)
		case input.Release, input.Cancel:
			if vs.mouseButtons&(1<<pointer.Button) == 0 {
				continue
			}
			vs.mouseButtons &^= 1 << pointer.Button
			event := w.mouseEvent(vt.MouseRelease, pointer.Pos, pointer.Mods, r, v)
			event.Button = pointer.Button
			out = appendMouse(out, event, modes)
		case input.Move:
			if pointer.Mods.Has(input.ModShift) || (!inside || !w.ia.Hovered()) && vs.mouseButtons == 0 {
				continue
			}
			event := w.mouseEvent(vt.MouseMove, pointer.Pos, pointer.Mods, r, v)
			for button := input.ButtonLeft; button <= input.ButtonMiddle; button++ {
				if vs.mouseButtons&(1<<button) != 0 {
					event.Button, event.ButtonDown = button, true
					break
				}
			}
			out = appendMouse(out, event, modes)
		}
	}
	return out
}

func appendMouse(out []effect, event vt.MouseEvent, modes vt.Modes) []effect {
	if b, ok := vt.EncodeMouse(event, modes); ok {
		return append(out, effect{send: b})
	}
	return out
}

func (w *ViewW) wheelInput(v *vt.Terminal, p pending, r geom.Rect, out []effect) []effect {
	vs, modes := w.vs, v.Modes()
	vs.wheelAcc += p.wheel
	vs.wheelHorizontal += p.wheelX
	n, horizontal := int(vs.wheelAcc/vs.m.lineH), int(vs.wheelHorizontal/vs.m.cellW)
	vs.wheelAcc -= float32(n) * vs.m.lineH
	vs.wheelHorizontal -= float32(horizontal) * vs.m.cellW
	n, horizontal = min(max(n, -256), 256), min(max(horizontal, -256), 256)
	if p.wheelMods.Has(input.ModShift) || modes.MouseTracking == vt.MouseTrackingOff && !modes.AlternateScreen {
		s := v.Screen()
		if w.t.remote != nil {
			offset, _, _ := w.remoteScroll(s, r)
			w.setRemoteScroll(s, r, offset-n)
		} else {
			s.SetViewOffset(s.ViewOffset() - n)
		}
		return out
	}
	if w.t.remote != nil && !w.overRemoteMouseGrid(v.Screen(), r, p.wheelPos) {
		return out
	}
	if modes.MouseTracking != vt.MouseTrackingOff {
		for _, direction := range []struct {
			count  int
			action vt.MouseAction
		}{{n, vt.MouseWheelUp}, {-n, vt.MouseWheelDown}, {horizontal, vt.MouseWheelLeft}, {-horizontal, vt.MouseWheelRight}} {
			if direction.count > 0 {
				event := w.mouseEvent(direction.action, p.wheelPos, p.wheelMods, r, v)
				for range direction.count {
					out = appendMouse(out, event, modes)
				}
			}
		}
	} else if modes.AlternateScroll {
		key := input.KeyUp
		if n < 0 {
			key, n = input.KeyDown, -n
		}
		b, _ := vt.EncodeKey(input.KeyEvent{Key: key, Down: true}, modes)
		for range n {
			out = append(out, effect{send: b})
		}
	}
	return out
}
