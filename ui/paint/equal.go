package paint

import (
	"math"
	"reflect"

	"github.com/tangoui/tango/ui/internal/paintstate"
)

func init() {
	paintstate.EqualOp = func(a, b any) bool { return equalOp(a.(Op), b.(Op)) }
}

// equalOp compares a command's recorded fields exactly. Resource handles
// retain identity, while paths are immutable values after recording.
func equalOp(a, b Op) bool {
	return equalOpField(reflect.ValueOf(a), reflect.ValueOf(b))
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
			return equalOpField(a.Elem().FieldByName("Segs"), b.Elem().FieldByName("Segs"))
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
