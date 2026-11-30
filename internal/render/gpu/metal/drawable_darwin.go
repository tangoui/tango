//go:build darwin

package metal

import (
	"image"
	"runtime"
	"sync"
	"time"
)

// drawableSource keeps at most one acquisition in flight or one retained
// drawable ready for the UI thread. Rendering and submission stay on the
// owning thread. A worker may outlive Close while Core Animation returns
// from nextDrawable, so it holds its own reference to the layer.
type drawableSource struct {
	mu         sync.Mutex
	wake       func()
	size       image.Point
	generation uint64
	getting    bool
	waiting    bool
	closed     bool
	ready      id
}

func (s *drawableSource) take(size image.Point) id {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.size != size {
		s.generation++
		s.size = size
		release(s.ready)
		s.ready = 0
	}
	drawable := s.ready
	s.ready = 0
	s.waiting = drawable == 0
	return drawable
}

func (s *drawableSource) prefetch(layer id, next func(id) id) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.getting || s.ready != 0 {
		return
	}
	s.getting = true
	go s.acquire(retain(layer), next, s.generation, s.size)
}

func (s *drawableSource) acquire(layer id, next func(id) id, generation uint64, size image.Point) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer autoreleasePool()()
	drawable := retain(next(layer))
	release(layer)
	if drawable != 0 {
		texture := drawable.Send(sel("texture"))
		if int(msgU64(texture, sel("width"))) != size.X || int(msgU64(texture, sel("height"))) != size.Y {
			release(drawable)
			drawable = 0
		}
	}
	if drawable == 0 {
		// A hidden window may fail immediately. Pace retries without tying
		// up its UI thread or building frames at the display rate.
		time.Sleep(250 * time.Millisecond)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.getting = false
	if s.closed || generation != s.generation {
		release(drawable)
	} else {
		s.ready = drawable
	}
	if !s.closed && s.waiting {
		s.waiting = false
		s.wake()
	}
}

func (s *drawableSource) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	release(s.ready)
	s.ready = 0
}
