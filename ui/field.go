package ui

import (
	"fmt"
	"reflect"
	"sync"
	"unsafe"

	"github.com/tangoui/tango/ui/internal/reactive"
)

type fieldKey struct {
	offset uintptr
	typ    reflect.Type
}

var signalFieldsMu sync.Mutex

type signalFields struct {
	values map[fieldKey]any
}

type fieldValue[T any] struct {
	value T
	force uint64
}

type fieldSignal[T any] struct {
	value  *reactive.Computed[fieldValue[T]]
	peek   func() T
	update func(func(T) T)
	notify func()
}

// Field returns the signal for a field of parent. The selector must return the
// address of a field within the supplied value. Repeated calls for the same
// parent and field return the same signal. Writes update the field in a copy
// of the parent value. Reads of comparable fields track changes to the field's
// value. Reads of noncomparable fields track every change to the parent.
func Field[S, F any](parent *Signal[S], field func(*S) *F) *Signal[F] {
	// Give zero-sized parent values their own address for validation.
	var sample struct {
		_     byte
		value S
		_     byte
	}
	fieldPtr := field(&sample.value)
	offset := uintptr(unsafe.Pointer(fieldPtr)) - uintptr(unsafe.Pointer(&sample.value))
	size := unsafe.Sizeof(sample.value)
	if fieldPtr == nil || offset > size || unsafe.Sizeof(*fieldPtr) > size-offset {
		panic(fmt.Sprintf("ui.Field: selector returned an address outside %v", reflect.TypeFor[S]()))
	}
	key := fieldKey{offset, reflect.TypeFor[F]()}
	signalFieldsMu.Lock()
	defer signalFieldsMu.Unlock()
	if parent.fields == nil {
		parent.fields = &signalFields{values: make(map[fieldKey]any)}
	}
	if cached := parent.fields.values[key]; cached != nil {
		return cached.(*Signal[F])
	}

	at := func(s *S) *F { return (*F)(unsafe.Add(unsafe.Pointer(s), offset)) }
	force := reactive.NewSource(struct{}{}, nil)
	var equal func(fieldValue[F], fieldValue[F]) bool
	if eq := reactiveEquality[F](); eq != nil {
		equal = func(a, b fieldValue[F]) bool { return a.force == b.force && eq(a.value, b.value) }
	}
	f := &fieldSignal[F]{
		value: reactive.NewComputed(func(g *reactive.Graph) fieldValue[F] {
			s := parent.read(g)
			force.Read(g)
			return fieldValue[F]{value: *at(&s), force: force.Version(g)}
		}, equal),
		peek: func() F {
			s := parent.Peek()
			return *at(&s)
		},
		update: func(fn func(F) F) {
			parent.Update(func(s S) S {
				p := at(&s)
				*p = fn(*p)
				return s
			})
		},
		notify: func() {
			force.Notify()
			parent.Notify()
		},
	}
	var zero F
	s := &Signal[F]{field: f, watchSlice: isWidgetSlice(zero)}
	parent.fields.values[key] = s
	return s
}

func (f *fieldSignal[T]) read(g *reactive.Graph) T { return f.value.Read(g).value }
