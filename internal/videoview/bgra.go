package videoview

import (
	"image"
	"sync"
	"sync/atomic"
)

// ExternalBGRA is a borrowed premultiplied BGRA bitmap. Pix is immutable
// until the release function returned by the source is called.
type ExternalBGRA struct {
	Size   image.Point
	Stride int
	Pix    []byte
}

type externalBGRASource func(gen uint64) (ExternalBGRA, func(), bool)

var bgraSources sync.Map
var bgraSourceID atomic.Uintptr

// RegisterExternalBGRA assigns a stable paint.ExternalTexture handle to a
// source. Acquire must return the requested generation or report it missing.
// Unregister after the last render using the handle has returned.
func RegisterExternalBGRA(acquire func(uint64) (ExternalBGRA, func(), bool)) (handle uintptr, unregister func()) {
	handle = bgraSourceID.Add(1)
	bgraSources.Store(handle, externalBGRASource(acquire))
	return handle, func() { bgraSources.Delete(handle) }
}

func AcquireExternalBGRA(handle uintptr, gen uint64) (ExternalBGRA, func(), bool) {
	if acquire, ok := bgraSources.Load(handle); ok {
		return acquire.(externalBGRASource)(gen)
	}
	return ExternalBGRA{}, nil, false
}
