package devkit

import (
	"fmt"
	"image"

	"github.com/tangoui/tango/internal/render/gpu"
)

type retainedTexture[T comparable] struct {
	texture T
	size    image.Point
}

// RetainedTextures owns independent, exactly sized targets by layer ID.
type RetainedTextures[T comparable] struct {
	resident map[uint64]retainedTexture[T]
}

func (p *RetainedTextures[T]) Bind(f *gpu.Frame, tex []T, sizes []image.Point, allocate func(image.Point) (T, error), release func(T)) error {
	if f.PreserveRetained {
		return nil
	}
	if len(f.Retained) == 0 {
		p.Close(release)
		return nil
	}
	next := make(map[uint64]retainedTexture[T], len(f.Retained))
	var newTextures []T
	committed := false
	defer func() {
		if !committed {
			for _, t := range newTextures {
				release(t)
			}
		}
	}()
	var zero T
	for _, layer := range f.Retained {
		n := layer.Target
		if layer.ID == 0 || n <= 0 || n >= len(tex) || tex[n] != zero ||
			layer.Size != f.Layers[n-1].Size || layer.Size.X <= 0 || layer.Size.Y <= 0 {
			return fmt.Errorf("invalid retained layer %+v", layer)
		}
		if _, duplicate := next[layer.ID]; duplicate {
			return fmt.Errorf("duplicate retained layer ID %d", layer.ID)
		}
		entry, ok := p.resident[layer.ID]
		if layer.Fresh {
			t, err := allocate(layer.Size)
			if err != nil {
				return &AllocError{err}
			}
			newTextures = append(newTextures, t)
			entry = retainedTexture[T]{t, layer.Size}
		} else if !ok || entry.size != layer.Size {
			return gpu.ErrNotRetained
		}
		next[layer.ID] = entry
		tex[n], sizes[n] = entry.texture, entry.size
	}
	for id, old := range p.resident {
		if entry, alive := next[id]; !alive || entry.texture != old.texture {
			release(old.texture)
		}
	}
	p.resident = next
	committed = true
	return nil
}

func (p *RetainedTextures[T]) Close(release func(T)) {
	for _, old := range p.resident {
		release(old.texture)
	}
	clear(p.resident)
}

// MarkRetainedStarted preserves an existing texture on the first batch.
// Fresh targets still get the device's normal transparent clear.
func MarkRetainedStarted(f *gpu.Frame, started []bool) {
	for _, layer := range f.Retained {
		if !layer.Fresh {
			started[layer.Target] = true
		}
	}
}
