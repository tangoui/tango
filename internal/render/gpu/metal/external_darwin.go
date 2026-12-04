//go:build darwin

package metal

import (
	"fmt"

	"github.com/ebitengine/purego/objc"
	"github.com/tangoui/tango/internal/render/gpu"
)

func (*Device) SamplesExternal() bool { return true }

func (d *Device) bindExternal(b gpu.ExternalBind) error {
	if b.ID <= 0 || b.Handle == 0 || b.W <= 0 || b.H <= 0 {
		return fmt.Errorf("metal: invalid external texture %+v", b)
	}
	// The cache tracks the texture binding. The read lease belongs to the
	// command buffer that samples the binding.
	b.Lease = nil
	b.Gen = 0
	if d.externals[b.ID] == b && d.images[b.ID] != 0 {
		return nil
	}
	desc := msgTexDesc(class("MTLTextureDescriptor"), sel("texture2DDescriptorWithPixelFormat:width:height:mipmapped:"), pixelFormatBGRA8Unorm, uint64(b.W), uint64(b.H), false)
	msgSetU64(desc, sel("setUsage:"), usageShaderRead)
	msgSetU64(desc, sel("setStorageMode:"), storageModeShared)
	tex := d.dev.Send(sel("newTextureWithDescriptor:iosurface:plane:"), desc, b.Handle, uintptr(0))
	if tex == 0 {
		return fmt.Errorf("metal: could not bind external texture %d (%dx%d)", b.ID, b.W, b.H)
	}
	release(d.images[b.ID])
	d.images[b.ID] = tex
	delete(d.imageSizes, b.ID)
	if d.externals == nil {
		d.externals = make(map[int]gpu.ExternalBind)
	}
	d.externals[b.ID] = b
	return nil
}

// holdExternalReads must run after successful encoding and before commit.
// Return whether any caller relies on Execute completing its read inline.
func holdExternalReads(cb id, binds []gpu.ExternalBind) (wait bool) {
	for _, b := range binds {
		if b.Lease == nil || b.Lease.Acquire == nil {
			wait = true
			continue
		}
		done := b.Lease.Acquire()
		block := objc.NewBlock(func(_ objc.Block, _ id) {
			if done != nil {
				done()
			}
		})
		msgSetID(cb, sel("addCompletedHandler:"), id(block))
		block.Release()
	}
	return wait
}
