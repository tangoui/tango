//go:build linux && !android

package gl

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

type displayBackend struct {
	getType   func() uintptr
	getNative func(uintptr) unsafe.Pointer
}

var displayBackends = sync.OnceValue(func() [2]displayBackend {
	var backends [2]displayBackend
	gdk, err := purego.Dlopen("libgdk-3.so.0", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return backends
	}
	for i, names := range [][2]string{
		{"gdk_x11_display_get_type", "gdk_x11_display_get_xdisplay"},
		{"gdk_wayland_display_get_type", "gdk_wayland_display_get_wl_display"},
	} {
		typ, _ := purego.Dlsym(gdk, names[0])
		get, _ := purego.Dlsym(gdk, names[1])
		if typ != 0 && get != 0 {
			purego.RegisterFunc(&backends[i].getType, typ)
			purego.RegisterFunc(&backends[i].getNative, get)
		}
	}
	return backends
})

func nativeDisplays(display uintptr) (x11, wayland unsafe.Pointer) {
	if display != 0 {
		backends := displayBackends()
		for i, out := range []*unsafe.Pointer{&x11, &wayland} {
			b := backends[i]
			if b.getType != nil && gtkGL.isA(display, b.getType()) != 0 {
				*out = b.getNative(display)
			}
		}
	}
	return
}
