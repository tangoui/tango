// Package scopewake connects model changes in UI subpackages to their views.
package scopewake

import "sync"

// Observe is installed by ui. The identity is the view node ID.
var Observe func(context any, identity uint64, model any, subscribe func(func()) func()) func()

// Wake is installed by ui and captures the currently building scope.
var Wake func(context any) func()

// Listeners holds the scopes that view a model. Notifications run after
// the mutation without holding the registration lock.
type Listeners struct {
	mu   sync.Mutex
	next uint64
	subs map[uint64]func()
}

func (l *Listeners) Add(fn func()) func() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.next++
	id := l.next
	if l.subs == nil {
		l.subs = make(map[uint64]func())
	}
	l.subs[id] = fn
	return func() {
		l.mu.Lock()
		delete(l.subs, id)
		l.mu.Unlock()
	}
}

func (l *Listeners) Notify() {
	l.mu.Lock()
	var local [4]func()
	callbacks := local[:0]
	for _, fn := range l.subs {
		callbacks = append(callbacks, fn)
	}
	l.mu.Unlock()
	for _, fn := range callbacks {
		fn()
	}
}

// Touch schedules the current scope after a widget updates private state.
var Touch func(context any)

// RetainBox retrieves an ID-keyed slot from the current scope.
var RetainBox func(context any, identity uint64) *any

// State retrieves a built-in widget's state by node identity.
func State[T any, ID ~uint64](ctx any, id ID, init func() T) *T {
	slot := RetainBox(ctx, uint64(id))
	if old, ok := (*slot).(*T); ok {
		return old
	}
	value := new(T)
	if init != nil {
		*value = init()
	}
	*slot = value
	return value
}
