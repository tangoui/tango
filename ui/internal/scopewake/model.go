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
