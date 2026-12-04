package mpv

import "time"

// Six slots cover 60 ms of fence latency at 60 fps plus scheduling slack.
const pendingFrameLimit = 6

type queuedFrame[T comparable] struct {
	value  T
	seq    uint64
	target time.Time
}

// frameQueue is independent of the backing textures and clock. The producer
// and presenter serialize access with their shared buffer lock.
type frameQueue[T comparable] struct {
	current    queuedFrame[T]
	pending    [pendingFrameLimit]queuedFrame[T]
	count      int
	limit      int
	generation uint64
	evicted    uint64
	notReady   uint64
}

func (q *frameQueue[T]) full() bool {
	limit := q.limit
	if limit == 0 {
		limit = len(q.pending)
	}
	return q.count == limit
}

func (q *frameQueue[T]) push(value T, target time.Time) bool {
	if q.full() {
		return false
	}
	q.generation++
	q.pending[q.count] = queuedFrame[T]{value: value, seq: q.generation, target: target}
	q.count++
	return true
}

func (q *frameQueue[T]) discardPending() {
	clear(q.pending[:q.count])
	q.count = 0
}

func (q *frameQueue[T]) show(index int) {
	q.current = q.pending[index]
	q.evicted += uint64(index)
	n := copy(q.pending[:], q.pending[index+1:q.count])
	clear(q.pending[n:q.count])
	q.count = n
}

func (q *frameQueue[T]) take(now time.Time, ready func(T) bool) queuedFrame[T] {
	// Prefer the oldest eligible frame. A blocked head may be skipped
	// only when a later frame can actually be presented now.
	for i, f := range q.pending[:q.count] {
		if f.target.After(now) {
			continue
		}
		if ready(f.value) {
			q.show(i)
			break
		}
		if i == 0 {
			q.notReady++
		}
	}
	return q.current
}

func (q *frameQueue[T]) takeLatest(ready func(T) bool) queuedFrame[T] {
	for i := q.count - 1; i >= 0; i-- {
		if ready(q.pending[i].value) {
			q.show(i)
			break
		}
	}
	return q.current
}

func (q *frameQueue[T]) nextReady(now time.Time, ready func(T) bool) time.Time {
	var next time.Time
	for _, f := range q.pending[:q.count] {
		if !ready(f.value) {
			continue
		}
		if !f.target.After(now) {
			return now
		}
		if next.IsZero() || f.target.Before(next) {
			next = f.target
		}
	}
	return next
}

func (q *frameQueue[T]) holds(value T) bool {
	if value == q.current.value {
		return true
	}
	for _, f := range q.pending[:q.count] {
		if f.value == value {
			return true
		}
	}
	return false
}
