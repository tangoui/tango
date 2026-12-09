//go:build linux && !android

package mpv

import (
	"runtime"
	"testing"
	"unsafe"
)

func TestFrameTargetWithLibmpv(t *testing.T) {
	api, err := load("")
	if err != nil {
		t.Skipf("libmpv unavailable: %v", err)
	}
	player := api.create()
	if player == 0 {
		t.Fatal("mpv_create returned null")
	}
	defer api.destroy(player)
	if err := api.check("initialize", api.initialize(player)); err != nil {
		t.Fatal(err)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	params := [...]renderParam{{kind: renderAPIType, value: unsafe.Pointer(cString("sw"))}, {}}
	var context uintptr
	status := api.renderCreate(&context, player, &params[0])
	runtime.KeepAlive(params)
	if err := api.check("create software render context", status); err != nil {
		t.Fatal(err)
	}
	defer api.renderFree(context)
	if target, err := api.frameTarget(player, context); err != nil || !target.IsZero() {
		t.Fatalf("frameTarget before loading a video = (%v, %v), want (zero time, nil)", target, err)
	}
}
