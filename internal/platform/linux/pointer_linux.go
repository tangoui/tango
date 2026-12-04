//go:build linux && !android

package linux

import (
	"slices"
	"sync"
	"unsafe"

	"github.com/tangoui/tango/internal/platform"
)

var xPointer struct {
	once      sync.Once
	display   func(ptr) ptr
	xid       func(ptr) uintptr
	root      func(ptr) uintptr
	query     func(ptr, uintptr, *uintptr, *uintptr, *int32, *int32, *int32, *int32, *uint32) int32
	translate func(ptr, uintptr, uintptr, int32, int32, *int32, *int32, *uintptr) int32
	tree      func(ptr, uintptr, *uintptr, *uintptr, *ptr, *uint32) int32
	free      func(ptr) int32
	atom      func(ptr, string, int32) uintptr
	property  func(ptr, uintptr, uintptr, int, int, int32, uintptr, *uintptr, *int32, *uintptr, *uintptr, *unsafe.Pointer) int32
	scale     func(ptr) int32
	ok        bool
}

func (b *backend) ReadPointer() (platform.PointerState, error) {
	if wx.x11DisplayType == nil || wx.displayGetDefault == nil || wx.widgetGetWindow == nil {
		return platform.PointerState{}, platform.ErrUnsupported
	}
	display := wx.displayGetDefault()
	if display == 0 || !wx.typeIsA(display, wx.x11DisplayType()) {
		return platform.PointerState{}, platform.ErrUnsupported
	}
	xPointer.once.Do(func() {
		x11, _, _ := open("libX11.so.6")
		var bd binder
		xPointer.ok = x11 != 0 &&
			bd.opt(&xPointer.display, "gdk_x11_display_get_xdisplay", wx.gdk) &&
			bd.opt(&xPointer.xid, "gdk_x11_window_get_xid", wx.gdk) &&
			bd.opt(&xPointer.scale, "gdk_window_get_scale_factor", wx.gdk) &&
			bd.opt(&xPointer.root, "XDefaultRootWindow", x11) &&
			bd.opt(&xPointer.query, "XQueryPointer", x11) &&
			bd.opt(&xPointer.translate, "XTranslateCoordinates", x11) &&
			bd.opt(&xPointer.tree, "XQueryTree", x11) &&
			bd.opt(&xPointer.free, "XFree", x11) &&
			bd.opt(&xPointer.atom, "XInternAtom", x11) &&
			bd.opt(&xPointer.property, "XGetWindowProperty", x11)
	})
	if !xPointer.ok {
		return platform.PointerState{}, platform.ErrUnsupported
	}
	d := xPointer.display(display)
	root := xPointer.root(d)
	var rootReturn, hit uintptr
	var x, y, relativeX, relativeY int32
	var mask uint32
	if xPointer.query(d, root, &rootReturn, &hit, &x, &y, &relativeX, &relativeY, &mask) == 0 {
		return platform.PointerState{}, platform.ErrUnsupported
	}
	scale := int32(1)
	for _, s := range b.surfaces {
		if gdk := wx.widgetGetWindow(s.win); gdk != 0 {
			scale = max(1, xPointer.scale(gdk))
			break
		}
	}
	sx, sy := screenOrigin().toContract(int(x/scale), int(y/scale))
	pointer := platform.PointerState{ScreenX: sx, ScreenY: sy, Down: mask&(1<<8) != 0}
	for id, s := range b.surfaces {
		gdk := wx.widgetGetWindow(s.win)
		if gdk == 0 || hit == 0 || !belowX11Frame(d, xPointer.xid(gdk), hit, root) {
			continue
		}
		pointer.Surface = id
		pointer.OnWindow = true
		view := wx.widgetGetWindow(s.web)
		if view != 0 && xPointer.translate(d, root, xPointer.xid(view), x, y, &relativeX, &relativeY, &hit) != 0 {
			pointer.X, pointer.Y = int(relativeX/scale), int(relativeY/scale)
			width, height := s.nativeSize()
			pointer.InContent = pointer.X >= 0 && pointer.Y >= 0 && pointer.X < width && pointer.Y < height
		}
		break
	}
	if pointer.Surface == 0 && hit != 0 {
		pointer.OnWindow = !x11DesktopHit(d, hit)
	}
	return pointer, nil
}

func x11DesktopHit(display ptr, hit uintptr) bool {
	windowType := xPointer.atom(display, "_NET_WM_WINDOW_TYPE", 1)
	desktop := xPointer.atom(display, "_NET_WM_WINDOW_TYPE_DESKTOP", 1)
	if windowType == 0 || desktop == 0 {
		return false
	}
	// Window managers usually reparent desktop windows under a frame.
	for hit != 0 {
		var actual, count, after uintptr
		var format int32
		var data unsafe.Pointer
		status := xPointer.property(display, hit, windowType, 0, 16, 0, 4, &actual, &format, &count, &after, &data)
		found := false
		if data != nil {
			if status == 0 && format == 32 && count != 0 {
				found = slices.Contains(unsafe.Slice((*uintptr)(data), int(count)), desktop)
			}
			xPointer.free(ptr(uintptr(data)))
		}
		if found {
			return true
		}
		var root, child uintptr
		var x, y, rx, ry int32
		var mask uint32
		if xPointer.query(display, hit, &root, &child, &x, &y, &rx, &ry, &mask) == 0 || child == hit {
			break
		}
		hit = child
	}
	return false
}

func belowX11Frame(display ptr, window, frame, root uintptr) bool {
	for window != 0 && window != root {
		if window == frame {
			return true
		}
		var outer, parent uintptr
		var children ptr
		var count uint32
		ok := xPointer.tree(display, window, &outer, &parent, &children, &count)
		if children != 0 {
			xPointer.free(children)
		}
		if ok == 0 || parent == window {
			break
		}
		window = parent
	}
	return false
}
