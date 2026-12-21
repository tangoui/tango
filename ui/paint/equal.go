package paint

import (
	"math"
	"reflect"
	"slices"

	"github.com/tangoui/tango/ui/internal/paintstate"
)

func init() {
	paintstate.EqualOp = func(a, b any) bool { return equalOp(a.(Op), b.(Op)) }
}

// equalOp compares a command's recorded fields exactly. Resource handles
// retain identity, while paths are immutable values after recording.
func equalOp(a, b Op) bool {
	// Animation layer detection compares independently recorded drawing
	// commands every frame. Keep the unbounded geometry and glyph data
	// on typed paths so reflect.Interface does not box every coordinate.
	switch a := a.(type) {
	case FillPath:
		b, ok := b.(FillPath)
		return ok && a.Color == b.Color && equalPath(a.Path, b.Path)
	case Text:
		b, ok := b.(Text)
		return ok && equalText(a, b)
	}
	return equalOpField(reflect.ValueOf(a), reflect.ValueOf(b))
}

func equalFloat(a, b float32) bool {
	return math.Float32bits(a) == math.Float32bits(b)
}

func equalPath(a, b *Path) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil || (a.Segs == nil) != (b.Segs == nil) {
		return false
	}
	return slices.EqualFunc(a.Segs, b.Segs, func(a, b Seg) bool {
		if a.Op != b.Op {
			return false
		}
		for i, p := range a.P {
			q := b.P[i]
			if !equalFloat(p.X, q.X) || !equalFloat(p.Y, q.Y) {
				return false
			}
		}
		return true
	})
}

func equalText(a, b Text) bool {
	return equalFloat(a.Origin.X, b.Origin.X) && equalFloat(a.Origin.Y, b.Origin.Y) &&
		a.Color == b.Color && a.Stroke.Color == b.Stroke.Color && equalFloat(a.Stroke.Width, b.Stroke.Width) &&
		(a.Glyphs == nil) == (b.Glyphs == nil) && slices.EqualFunc(a.Glyphs, b.Glyphs, func(a, b Glyph) bool {
		return a.ID == b.ID && equalFloat(a.Size, b.Size) && equalFloat(a.X, b.X) &&
			equalFloat(a.Y, b.Y) && equalFloat(a.Skew, b.Skew) &&
			equalOpField(reflect.ValueOf(a.Src), reflect.ValueOf(b.Src))
	}) &&
		(a.Shadows == nil) == (b.Shadows == nil) && slices.EqualFunc(a.Shadows, b.Shadows, func(a, b TextShadow) bool {
		return a.Color == b.Color && equalFloat(a.X, b.X) && equalFloat(a.Y, b.Y) && equalFloat(a.Blur, b.Blur)
	})
}

var pathPointerType = reflect.TypeFor[*Path]()

func equalOpField(a, b reflect.Value) bool {
	if !a.IsValid() || !b.IsValid() {
		return a.IsValid() == b.IsValid()
	}
	if a.Type() != b.Type() {
		return false
	}
	switch a.Kind() {
	case reflect.Struct:
		for i := range a.NumField() {
			if !equalOpField(a.Field(i), b.Field(i)) {
				return false
			}
		}
		return true
	case reflect.Slice, reflect.Array:
		if a.Len() != b.Len() || a.Kind() == reflect.Slice && a.IsNil() != b.IsNil() {
			return false
		}
		for i := range a.Len() {
			if !equalOpField(a.Index(i), b.Index(i)) {
				return false
			}
		}
		return true
	case reflect.Float32:
		// Converting through reflect.Value.Float would quiet signaling NaNs.
		return math.Float32bits(a.Interface().(float32)) == math.Float32bits(b.Interface().(float32))
	case reflect.Float64:
		return math.Float64bits(a.Float()) == math.Float64bits(b.Float())
	case reflect.Pointer:
		if a.Type() == pathPointerType && !a.IsNil() && !b.IsNil() {
			return equalPath(a.Interface().(*Path), b.Interface().(*Path))
		}
		return a.Pointer() == b.Pointer()
	case reflect.Interface:
		if a.IsNil() || b.IsNil() {
			return a.IsNil() == b.IsNil()
		}
		// Glyph providers and images are renderer resources.
		a, b = a.Elem(), b.Elem()
		if a.Type() != b.Type() {
			return false
		}
		if a.Kind() == reflect.Pointer {
			return a.Pointer() == b.Pointer()
		}
		return equalOpField(a, b)
	default:
		return a.Comparable() && a.Equal(b)
	}
}
