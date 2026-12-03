//go:build darwin && !ios

package darwin

import (
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/tangoui/tango/internal/platform"
)

var pointerHit struct {
	once         sync.Once
	windowNumber func(id, objc.SEL, nsPoint, int) int
	convertRect  func(id, objc.SEL, nsRect, id) nsRect
	windowInfo   func(uint32, uint32) id
}

func (b *backend) ReadPointer() (platform.PointerState, error) {
	initDrag()
	pointerHit.once.Do(func() {
		purego.RegisterFunc(&pointerHit.windowNumber, msgSendAddr)
		rectReturn := msgSendAddr
		if isAMD64 {
			rectReturn = mustDlsym(libObjC, "objc_msgSend_stret")
		}
		purego.RegisterFunc(&pointerHit.convertRect, rectReturn)
		libCG := mustDlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics")
		purego.RegisterLibFunc(&pointerHit.windowInfo, libCG, "CGWindowListCopyWindowInfo")
	})
	var pointer platform.PointerState
	withPool(func() {
		location := dragState.msgLocation(class("NSEvent"), sel("mouseLocation"))
		top := primaryHeight()
		pointer.ScreenX, pointer.ScreenY = int(location.X), int(top-location.Y)
		pointer.Down = sendInt(class("NSEvent"), "pressedMouseButtons")&1 != 0
		number := pointerHit.windowNumber(class("NSWindow"), sel("windowNumberAtPoint:belowWindowWithWindowNumber:"), location, 0)
		for id, s := range b.surfaces {
			if s.win == 0 || number <= 0 || sendInt(s.win, "windowNumber") != number {
				continue
			}
			view := s.web
			if view == 0 {
				view = send(s.win, "contentView")
			}
			bounds := msgRect(view, sel("bounds"))
			inWindow := pointerHit.convertRect(view, sel("convertRect:toView:"), bounds, 0)
			onScreen := msgContentRectForRect(s.win, sel("convertRectToScreen:"), inWindow)
			platform.SetPointerSurface(&pointer, id, flipRect(onScreen, top))
			break
		}
		if pointer.Surface == 0 && number > 0 {
			// Ask WindowServer about the hit window with desktop elements excluded.
			const includingWindow, excludeDesktop = 1 << 3, 1 << 4
			if info := pointerHit.windowInfo(includingWindow|excludeDesktop, uint32(number)); info != 0 {
				pointer.OnWindow = sendInt(info, "count") != 0
				release(info)
			}
		}
	})
	return pointer, nil
}
