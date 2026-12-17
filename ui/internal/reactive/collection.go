package reactive

import (
	"sync"

	"github.com/tangoui/tango/ui/internal/pcoll"
)

// ChangeKind identifies a mutation in a collection's ordered log.
type ChangeKind uint8

const (
	Inserted ChangeKind = iota
	Updated
	Removed
	Moved
	Reset
)

// Change describes a mutation relative to the order at that point in the log.
type Change[K comparable] struct {
	Kind     ChangeKind
	Key      K
	From, To int
}

type collectionItem[K comparable, V any] struct {
	key   *K
	value V
}

// Snapshot is an immutable version of a collection.
type Snapshot[K comparable, V any] struct {
	seq     pcoll.Order[collectionItem[K, V]]
	index   pcoll.RefMap[K, pcoll.LeafID]
	version uint64
	end     uint64 // Offset after this version's last change.
}

func (s Snapshot[K, V]) Len() int        { return s.seq.Len() }
func (s Snapshot[K, V]) At(i int) (K, V) { item := s.seq.At(i); return *item.key, item.value }
func (s Snapshot[K, V]) KeyAt(i int) K   { return *s.seq.At(i).key }
func (s Snapshot[K, V]) IndexOf(key K) int {
	ref, leaf, ok := s.index.Lookup(key)
	if !ok {
		return -1
	}
	return rankEntry(s.seq, ref, leaf)
}
func rankEntry[K comparable, V any](seq pcoll.Order[collectionItem[K, V]], ref *K, leaf pcoll.LeafID) int {
	at, ok := seq.Rank(leaf, func(item collectionItem[K, V]) bool { return item.key == ref })
	if !ok {
		panic("reactive: invalid collection index")
	}
	return at
}
func (s Snapshot[K, V]) Get(key K) (V, bool) {
	ref, leaf, ok := s.index.Lookup(key)
	if !ok {
		var zero V
		return zero, false
	}
	item, ok := s.seq.Find(leaf, func(item collectionItem[K, V]) bool { return item.key == ref })
	return item.value, ok
}
func (s Snapshot[K, V]) Range(from, to int, fn func(int, K, V) bool) {
	s.seq.Range(from, to, func(i int, item collectionItem[K, V]) bool { return fn(i, *item.key, item.value) })
}

// CollectionSource serializes writes and publishes immutable snapshots.
type CollectionSource[K comparable, V any] struct {
	mu      sync.Mutex
	latest  Snapshot[K, V]
	log     changeLog[K]
	cursors map[*logReader]struct{}
}

func buildSnapshot[K comparable, V any](keys []K, values []V) Snapshot[K, V] {
	if len(keys) != len(values) {
		panic("reactive: collection keys and values have different lengths")
	}
	items := make([]collectionItem[K, V], len(keys))
	for i, k := range keys {
		if k != k {
			panic("reactive: non-reflexive collection key")
		}
		items[i] = collectionItem[K, V]{new(k), values[i]}
	}
	seq := pcoll.NewOrder(items)
	var empty pcoll.RefMap[K, pcoll.LeafID]
	index := empty.Edit()
	seq.RangeLeaves(func(item collectionItem[K, V], leaf pcoll.LeafID) { index.Set(item.key, leaf) })
	snapshot := Snapshot[K, V]{seq: seq, index: index.Freeze()}
	if snapshot.index.Len() != len(keys) {
		panic("reactive: duplicate collection key")
	}
	return snapshot
}

func NewCollectionSource[K comparable, V any](keys []K, values []V) *CollectionSource[K, V] {
	return &CollectionSource[K, V]{latest: buildSnapshot(keys, values)}
}

func (s *CollectionSource[K, V]) Latest() Snapshot[K, V] {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.latest
}

func (s *CollectionSource[K, V]) Insert(at int, key K, v V) {
	s.write(func(b *CollectionBatch[K, V]) { b.Insert(at, key, v) })
}
func (s *CollectionSource[K, V]) Update(key K, v V) {
	s.write(func(b *CollectionBatch[K, V]) { b.Update(key, v) })
}
func (s *CollectionSource[K, V]) Patch(key K, f func(V) V) {
	s.write(func(b *CollectionBatch[K, V]) { b.Patch(key, f) })
}
func (s *CollectionSource[K, V]) Remove(key K) {
	s.write(func(b *CollectionBatch[K, V]) { b.Remove(key) })
}
func (s *CollectionSource[K, V]) Move(key K, to int) {
	s.write(func(b *CollectionBatch[K, V]) { b.Move(key, to) })
}
func (s *CollectionSource[K, V]) Reset(keys []K, values []V) {
	s.write(func(b *CollectionBatch[K, V]) {
		b.snapshot = buildSnapshot(keys, values)
		b.record(Change[K]{Kind: Reset, From: -1, To: -1})
	})
}

// Batch publishes all edits in one version. The callback runs under the
// source lock and must not access other sources or keep the batch.
func (s *CollectionSource[K, V]) Batch(f func(*CollectionBatch[K, V])) { s.write(f) }

func (s *CollectionSource[K, V]) write(f func(*CollectionBatch[K, V])) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := CollectionBatch[K, V]{snapshot: s.latest, active: true}
	defer func() { b = CollectionBatch[K, V]{} }()
	f(&b)
	if b.count == 0 {
		return
	}
	if b.index != nil {
		b.snapshot.seq = b.order.Freeze()
		b.snapshot.index = b.index.Freeze()
	}
	b.snapshot.version = s.latest.version + 1
	b.snapshot.end = s.latest.end + uint64(b.count)
	s.latest = b.snapshot
	oldEnd := s.log.end()
	cutoff := s.logCutoff(b.snapshot.end)
	if cutoff == b.snapshot.end {
		s.log.discardTo(cutoff)
		return
	}
	if cutoff > oldEnd {
		panic("reactive: invalid collection log cutoff")
	}
	s.log.discardTo(cutoff)
	s.log.append(b.first)
	for _, change := range b.more {
		s.log.append(change)
	}
}

// CollectionBatch accumulates an ordered group of edits during Batch.
type CollectionBatch[K comparable, V any] struct {
	snapshot Snapshot[K, V]
	order    pcoll.OrderEditor[collectionItem[K, V]]
	index    *pcoll.RefMapEditor[K, pcoll.LeafID]
	first    Change[K]
	more     []Change[K]
	count    int
	active   bool
}

func (b *CollectionBatch[K, V]) check() {
	if !b.active {
		panic("reactive: inactive collection batch")
	}
}
func (b *CollectionBatch[K, V]) record(change Change[K]) {
	if b.count == 0 {
		b.first = change
	} else {
		b.more = append(b.more, change)
	}
	b.count++
}
func (b *CollectionBatch[K, V]) edit() {
	b.check()
	if b.index != nil {
		return
	}
	b.index = b.snapshot.index.Edit()
	b.order = b.snapshot.seq.Edit(func(item collectionItem[K, V], leaf pcoll.LeafID) { b.index.Set(item.key, leaf) })
}

func (b *CollectionBatch[K, V]) Insert(at int, key K, v V) {
	b.edit()
	if key != key {
		panic("reactive: non-reflexive collection key")
	}
	if _, ok := b.index.Get(key); ok {
		panic("reactive: duplicate collection key")
	}
	if at == -1 {
		at = b.order.View().Len()
	}
	b.order.Insert(at, collectionItem[K, V]{new(key), v})
	b.record(Change[K]{Kind: Inserted, Key: key, From: -1, To: at})
}
func (b *CollectionBatch[K, V]) indexOf(key K) int {
	ref, leaf, ok := b.index.Lookup(key)
	if !ok {
		return -1
	}
	return rankEntry(b.order.View(), ref, leaf)
}
func (b *CollectionBatch[K, V]) Update(key K, v V) { b.Patch(key, func(V) V { return v }) }
func (b *CollectionBatch[K, V]) Patch(key K, f func(V) V) {
	b.edit()
	i := b.indexOf(key)
	if i < 0 {
		panic("reactive: missing collection key")
	}
	item := b.order.View().At(i)
	item.value = f(item.value)
	b.order.Set(i, item)
	b.record(Change[K]{Kind: Updated, Key: key, From: i, To: i})
}
func (b *CollectionBatch[K, V]) Remove(key K) {
	b.edit()
	i := b.indexOf(key)
	if i < 0 {
		return
	}
	item := b.order.View().At(i)
	b.order.Delete(i)
	b.index.Delete(item.key)
	b.record(Change[K]{Kind: Removed, Key: key, From: i, To: -1})
}
func (b *CollectionBatch[K, V]) Move(key K, to int) {
	b.edit()
	from := b.indexOf(key)
	if from < 0 || from == to {
		return
	}
	if to < 0 || to >= b.order.View().Len() {
		panic("reactive: invalid collection move")
	}
	item := b.order.View().At(from)
	b.order.Delete(from)
	b.order.Insert(to, item)
	b.record(Change[K]{Kind: Moved, Key: key, From: from, To: to})
}

// changeLog is a ring indexed by absolute change offsets. Discarded
// entries are zeroed so keys are retained only as long as necessary.
type changeLog[K comparable] struct {
	buf        []Change[K]
	start      uint64
	head, size int
}

func (l *changeLog[K]) end() uint64 { return l.start + uint64(l.size) }
func (l *changeLog[K]) append(change Change[K]) {
	if l.size == len(l.buf) {
		l.resize(max(16, 2*l.size))
	}
	l.buf[(l.head+l.size)%len(l.buf)] = change
	l.size++
}
func (l *changeLog[K]) resize(capacity int) {
	buf := make([]Change[K], capacity)
	l.copyTo(buf[:l.size], l.start)
	l.buf = buf
	l.head = 0
}
func (l *changeLog[K]) copyTo(out []Change[K], at uint64) {
	if len(out) == 0 {
		return
	}
	index := (l.head + int(at-l.start)) % len(l.buf)
	n := copy(out, l.buf[index:])
	copy(out[n:], l.buf[:len(out)-n])
}
func (l *changeLog[K]) discardTo(to uint64) {
	n := int(min(uint64(l.size), to-l.start))
	if n > 0 {
		first := min(n, len(l.buf)-l.head)
		clear(l.buf[l.head : l.head+first])
		clear(l.buf[:n-first])
		l.head = (l.head + n) % len(l.buf)
		l.size -= n
	}
	l.start = to
	if len(l.buf) > 8192 && l.size < len(l.buf)/4 {
		l.resize(max(4096, l.size*2))
	}
}

type logReader struct{ next uint64 }

// Cursor consumes changes independently of other readers. Close releases
// its position in the log when the consumer is unmounted.
type Cursor[K comparable] struct {
	next  func() ([]Change[K], bool)
	close func()
}

// Next returns changes in commit order. When reset is true, the caller
// must rebuild from the current snapshot before applying further changes.
func (c *Cursor[K]) Next() (changes []Change[K], reset bool) { return c.next() }
func (c *Cursor[K]) Close()                                  { c.close() }

func (s *CollectionSource[K, V]) newCursor() *Cursor[K] {
	s.mu.Lock()
	reader := s.registerReader(s.latest.end)
	s.mu.Unlock()
	return &Cursor[K]{next: func() ([]Change[K], bool) {
		s.mu.Lock()
		defer s.mu.Unlock()
		changes, reset := s.readLog(reader, s.latest.end, nil)
		s.trimLog()
		return changes, reset
	}, close: func() { s.mu.Lock(); defer s.mu.Unlock(); delete(s.cursors, reader); s.trimLog() }}
}

func (s *CollectionSource[K, V]) registerReader(at uint64) *logReader {
	reader := &logReader{next: at}
	if s.cursors == nil {
		s.cursors = make(map[*logReader]struct{})
	}
	s.cursors[reader] = struct{}{}
	return reader
}
func (s *CollectionSource[K, V]) readLog(reader *logReader, end uint64, scratch []Change[K]) ([]Change[K], bool) {
	from := reader.next
	reader.next = end
	if from == end {
		return scratch[:0], false
	}
	if from < s.log.start {
		return scratch[:0], true
	}
	changes := append(scratch[:0], make([]Change[K], end-from)...)
	s.log.copyTo(changes, from)
	return changes, false
}

// logCutoff is the first entry still needed by a reader that can catch up.
func (s *CollectionSource[K, V]) logCutoff(end uint64) uint64 {
	threshold := uint64(max(4096, s.latest.Len()/4))
	start := end
	for reader := range s.cursors {
		if reader.next >= s.log.start && end-reader.next <= threshold {
			start = min(start, reader.next)
		}
	}
	return start
}

func (s *CollectionSource[K, V]) trimLog() { s.log.discardTo(s.logCutoff(s.latest.end)) }
