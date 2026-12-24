package reactive

import (
	"slices"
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
	// Keep zero-sized values first so key-only collections need one pointer
	// per sequence entry, without Go's trailing zero-sized-field padding.
	value V
	key   *K
}

// flatCollection owns an immutable order shared by snapshots with only value edits.
type flatCollection[K comparable, V any] struct {
	count int
	at    func(int) (K, V)
	once  sync.Once
	index map[K]int
}

func (f *flatCollection[K, V]) indexOf(key K) int {
	f.once.Do(func() {
		f.index = make(map[K]int, f.count)
		for i := range f.count {
			k, _ := f.at(i)
			f.index[k] = i
		}
	})
	if at, ok := f.index[key]; ok {
		return at
	}
	return -1
}

// Snapshot is an immutable version of a collection.
type Snapshot[K comparable, V any] struct {
	flat         *flatCollection[K, V]
	edits        pcoll.Map[int, V]
	seq          pcoll.Order[collectionItem[K, V]]
	index        pcoll.RefMap[K, pcoll.LeafID]
	version      uint64
	orderVersion uint64
	end          uint64 // Offset after this version's last change.
}

func (s Snapshot[K, V]) Len() int {
	if s.flat != nil {
		return s.flat.count
	}
	return s.seq.Len()
}

func (s Snapshot[K, V]) At(i int) (K, V) {
	if s.flat != nil {
		k, v := s.flat.at(i)
		if s.edits.Len() != 0 {
			if edited, ok := s.edits.Get(i); ok {
				v = edited
			}
		}
		return k, v
	}
	item := s.seq.At(i)
	return *item.key, item.value
}

func (s Snapshot[K, V]) KeyAt(i int) K {
	if s.flat != nil {
		k, _ := s.flat.at(i)
		return k
	}
	return *s.seq.At(i).key
}

func (s Snapshot[K, V]) IndexOf(key K) int {
	if s.flat != nil {
		return s.flat.indexOf(key)
	}
	ref, leaf, ok := s.index.Lookup(key)
	if !ok {
		return -1
	}
	return rankEntry(s.seq, ref, leaf)
}

func (s Snapshot[K, V]) contains(key K) bool {
	if s.flat != nil {
		return s.flat.indexOf(key) >= 0
	}
	_, ok := s.index.Get(key)
	return ok
}

func rankEntry[K comparable, V any](seq pcoll.Order[collectionItem[K, V]], ref *K, leaf pcoll.LeafID) int {
	at, ok := seq.Rank(leaf, func(item collectionItem[K, V]) bool { return item.key == ref })
	if !ok {
		panic("reactive: invalid collection index")
	}
	return at
}
func (s Snapshot[K, V]) Get(key K) (V, bool) {
	if s.flat != nil {
		if i := s.flat.indexOf(key); i >= 0 {
			_, v := s.At(i)
			return v, true
		}
		var zero V
		return zero, false
	}
	ref, leaf, ok := s.index.Lookup(key)
	if !ok {
		var zero V
		return zero, false
	}
	item, ok := s.seq.Find(leaf, func(item collectionItem[K, V]) bool { return item.key == ref })
	return item.value, ok
}
func (s Snapshot[K, V]) Range(from, to int, fn func(int, K, V) bool) {
	if s.flat != nil {
		if from < 0 || to < from || to > s.flat.count {
			panic("pcoll: bad range")
		}
		for i := from; i < to; i++ {
			k, v := s.At(i)
			if !fn(i, k, v) {
				break
			}
		}
		return
	}
	s.seq.Range(from, to, func(i int, item collectionItem[K, V]) bool { return fn(i, *item.key, item.value) })
}

// CollectionSource serializes writes and publishes immutable snapshots.
type CollectionSource[K comparable, V any] struct {
	mu      sync.Mutex
	latest  Snapshot[K, V]
	log     changeLog[K]
	cursors map[*logReader]struct{}
	subs    []*collectionMirror[K, V]
}

// Single-page indexes use the editor to avoid the bulk partition buffers.
const bulkIndexThreshold = 256

func sliceSnapshot[K comparable, V any](count int, at func(int) (K, V)) Snapshot[K, V] {
	if count == 0 {
		return Snapshot[K, V]{}
	}
	seen := make(map[K]struct{}, count)
	for i := range count {
		k, _ := at(i)
		if k != k {
			panic("reactive: non-reflexive collection key")
		}
		if _, ok := seen[k]; ok {
			panic("reactive: duplicate collection key")
		}
		seen[k] = struct{}{}
	}
	return Snapshot[K, V]{flat: &flatCollection[K, V]{count: count, at: at}}
}

func buildSnapshot[K comparable, V any](keys []K, values []V) Snapshot[K, V] {
	if len(keys) != len(values) {
		panic("reactive: collection keys and values have different lengths")
	}
	keys, values = slices.Clone(keys), slices.Clone(values)
	return sliceSnapshot(len(keys), func(i int) (K, V) { return keys[i], values[i] })
}

func (s *Snapshot[K, V]) materialize() {
	items := make([]collectionItem[K, V], s.Len())
	s.Range(0, len(items), func(i int, k K, v V) bool {
		items[i] = collectionItem[K, V]{value: v, key: new(k)}
		return true
	})
	s.seq, s.index = buildCollectionOrder(items)
	s.flat, s.edits = nil, pcoll.Map[int, V]{}
}

func buildCollectionOrder[K comparable, V any](items []collectionItem[K, V]) (pcoll.Order[collectionItem[K, V]], pcoll.RefMap[K, pcoll.LeafID]) {
	seq := pcoll.NewOrder(items)
	if len(items) >= bulkIndexThreshold {
		index, unique := pcoll.BuildRefMap(len(items), func(add func(*K, pcoll.LeafID)) {
			seq.RangeLeaves(func(item collectionItem[K, V], leaf pcoll.LeafID) { add(item.key, leaf) })
		})
		if !unique {
			panic("reactive: duplicate collection key")
		}
		return seq, index
	}
	var empty pcoll.RefMap[K, pcoll.LeafID]
	index := empty.Edit()
	seq.RangeLeaves(func(item collectionItem[K, V], leaf pcoll.LeafID) { index.Set(item.key, leaf) })
	return seq, index.FreezeCompact()
}

func NewCollectionSource[K comparable, V any](keys []K, values []V) *CollectionSource[K, V] {
	return &CollectionSource[K, V]{latest: buildSnapshot(keys, values)}
}

// NewCollectionFromSlice takes an accessor over immutable slice storage.
func NewCollectionFromSlice[K comparable, V any](count int, at func(int) (K, V)) *CollectionSource[K, V] {
	return &CollectionSource[K, V]{latest: sliceSnapshot(count, at)}
}

// ResetFromSlice publishes a new immutable slice through the regular reset log.
func (s *CollectionSource[K, V]) ResetFromSlice(count int, at func(int) (K, V)) {
	s.reset(sliceSnapshot(count, at))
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
	s.reset(buildSnapshot(keys, values))
}

func (s *CollectionSource[K, V]) reset(snapshot Snapshot[K, V]) {
	s.write(func(b *CollectionBatch[K, V]) {
		b.snapshot = snapshot
		b.record(Change[K]{Kind: Reset, From: -1, To: -1})
	})
}

// Batch publishes all edits in one version. The callback runs under the
// source lock and must not access other sources or keep the batch.
func (s *CollectionSource[K, V]) Batch(f func(*CollectionBatch[K, V])) { s.write(f) }

func (s *CollectionSource[K, V]) write(f func(*CollectionBatch[K, V])) {
	var wakes [4]*Graph
	pending := wakes[:0]
	defer func() { signalWakes(pending) }()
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
	b.freezeValues()
	b.snapshot.version = s.latest.version + 1
	b.snapshot.orderVersion = s.latest.orderVersion
	if b.structural {
		b.snapshot.orderVersion++
	}
	b.snapshot.end = s.latest.end + uint64(b.count)
	s.latest = b.snapshot
	oldEnd := s.log.end()
	cutoff := s.logCutoff(b.snapshot.end)
	if cutoff > oldEnd && cutoff != b.snapshot.end {
		panic("reactive: invalid collection log cutoff")
	}
	s.log.discardTo(cutoff)
	if cutoff != b.snapshot.end {
		s.log.append(b.first)
		for _, change := range b.more {
			s.log.append(change)
		}
	}
	for _, m := range s.subs {
		if !m.queued && !m.graph.Stopped() {
			m.queued = true
			if m.graph.enqueue(m.refresh) {
				pending = append(pending, m.graph)
			}
		}
	}
}

// CollectionBatch accumulates an ordered group of edits during Batch.
type CollectionBatch[K comparable, V any] struct {
	snapshot   Snapshot[K, V]
	order      pcoll.OrderEditor[collectionItem[K, V]]
	index      *pcoll.RefMapEditor[K, pcoll.LeafID]
	values     pcoll.MapEditor[int, V]
	editValues bool
	first      Change[K]
	more       []Change[K]
	count      int
	active     bool
	structural bool
}

func (b *CollectionBatch[K, V]) check() {
	if !b.active {
		panic("reactive: inactive collection batch")
	}
}
func (b *CollectionBatch[K, V]) record(change Change[K]) {
	b.structural = b.structural || change.Kind != Updated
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
	if b.snapshot.flat != nil {
		b.freezeValues()
		b.snapshot.materialize()
	}
	b.index = b.snapshot.index.Edit()
	b.order = b.snapshot.seq.Edit(func(item collectionItem[K, V], leaf pcoll.LeafID) { b.index.Set(item.key, leaf) })
}

func (b *CollectionBatch[K, V]) freezeValues() {
	if b.editValues {
		b.snapshot.edits = b.values.Freeze()
		b.editValues = false
	}
}

func (b *CollectionBatch[K, V]) Insert(at int, key K, v V) {
	b.check()
	if key != key {
		panic("reactive: non-reflexive collection key")
	}
	if b.contains(key) {
		panic("reactive: duplicate collection key")
	}
	b.edit()
	if at == -1 {
		at = b.order.View().Len()
	}
	b.order.Insert(at, collectionItem[K, V]{value: v, key: new(key)})
	b.record(Change[K]{Kind: Inserted, Key: key, From: -1, To: at})
}

// InsertMissing inserts an entry only when the batch has no such key.
func InsertMissing[K comparable, V any](b *CollectionBatch[K, V], key K, value V) {
	InsertMissingAt(b, -1, key, value)
}

// InsertMissingAt inserts at the requested position if the key is absent.
func InsertMissingAt[K comparable, V any](b *CollectionBatch[K, V], at int, key K, value V) {
	b.check()
	if !b.contains(key) {
		b.Insert(at, key, value)
	}
}

func (b *CollectionBatch[K, V]) contains(key K) bool {
	if b.index == nil {
		return b.snapshot.contains(key)
	}
	_, ok := b.index.Get(key)
	return ok
}

func (b *CollectionBatch[K, V]) indexOf(key K) int {
	if b.index == nil {
		return b.snapshot.IndexOf(key)
	}
	ref, leaf, ok := b.index.Lookup(key)
	if !ok {
		return -1
	}
	return rankEntry(b.order.View(), ref, leaf)
}
func (b *CollectionBatch[K, V]) Update(key K, v V) { b.Patch(key, func(V) V { return v }) }
func (b *CollectionBatch[K, V]) Patch(key K, f func(V) V) {
	b.check()
	i := b.indexOf(key)
	if i < 0 {
		panic("reactive: missing collection key")
	}
	if b.snapshot.flat != nil {
		if !b.editValues {
			b.values = b.snapshot.edits.Edit()
			b.editValues = true
		}
		value, ok := b.values.Get(i)
		if !ok {
			_, value = b.snapshot.flat.at(i)
		}
		b.values.Set(i, f(value))
	} else {
		b.edit()
		item := b.order.View().At(i)
		item.value = f(item.value)
		b.order.Set(i, item)
	}
	b.record(Change[K]{Kind: Updated, Key: key, From: i, To: i})
}
func (b *CollectionBatch[K, V]) Remove(key K) {
	b.check()
	i := b.indexOf(key)
	if i < 0 {
		return
	}
	b.edit()
	item := b.order.View().At(i)
	b.order.Delete(i)
	b.index.Delete(item.key)
	b.record(Change[K]{Kind: Removed, Key: key, From: i, To: -1})
}
func (b *CollectionBatch[K, V]) Move(key K, to int) {
	b.check()
	from := b.indexOf(key)
	if from < 0 || from == to {
		return
	}
	b.edit()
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

type logReader struct {
	next      uint64
	orderOnly bool
}

func advanceOrderReaders(readers map[*logReader]struct{}, from, to uint64) {
	for reader := range readers {
		if reader.orderOnly && reader.next == from {
			reader.next = to
		}
	}
}

func orderChanges[K comparable](changes []Change[K]) []Change[K] {
	return slices.DeleteFunc(changes, func(change Change[K]) bool { return change.Kind == Updated })
}

// Cursor consumes changes independently of other readers. Close releases
// its position in the log when the consumer is unmounted.
type Cursor[K comparable] struct {
	next  func(readKind) ([]Change[K], bool)
	close func()
}

// Next returns changes in commit order. When reset is true, the caller
// must rebuild from the current snapshot before applying further changes.
func (c *Cursor[K]) Next() (changes []Change[K], reset bool) { return c.next(readChanges) }

// NextOrder consumes structural edits and tracks the sequence of keys.
func (c *Cursor[K]) NextOrder() ([]Change[K], bool) { return c.next(readOrder) }

func (c *Cursor[K]) Close() { c.close() }

func (s *CollectionSource[K, V]) newCursor() *Cursor[K] {
	s.mu.Lock()
	reader := s.registerReader(s.latest.end)
	s.mu.Unlock()
	return &Cursor[K]{next: func(kind readKind) ([]Change[K], bool) {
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

// A graph owns its mirror and dependency nodes. Writers touch only queued,
// while holding the source lock, and enqueue a refresh on the owning graph.
type collectionMirror[K comparable, V any] struct {
	graph    *Graph
	snapshot Snapshot[K, V]
	source   *CollectionSource[K, V]
	reader   *logReader
	queued   bool
	refresh  func()
	scratch  []Change[K]
	cursors  map[*logReader]struct{}
	closed   bool

	viewDeps[K]
}

func (s *CollectionSource[K, V]) mirror(g *Graph) *collectionMirror[K, V] {
	if m, ok := g.mirrors[s].(*collectionMirror[K, V]); ok {
		return m
	}
	if g.Closed() {
		panic("reactive: collection read on closed graph")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	m := &collectionMirror[K, V]{graph: g, source: s, snapshot: s.latest, viewDeps: viewDeps[K]{graph: g}}
	if !g.Stopped() {
		m.reader = s.registerReader(s.latest.end)
		s.subs = append(s.subs, m)
	}
	m.refresh = func() { s.refresh(m) }
	if g.mirrors == nil {
		g.mirrors = make(map[sourceHandle]any)
	}
	g.mirrors[s] = m
	return m
}

// View returns the version pinned by the graph without tracking a dependency.
func (s *CollectionSource[K, V]) View(g *Graph) Snapshot[K, V] { return s.mirror(g).snapshot }

func (s *CollectionSource[K, V]) resolve(g *Graph) viewSource[K, V] { return s.mirror(g) }
func (m *collectionMirror[K, V]) view() viewReader[K, V]            { return &m.snapshot }
func (m *collectionMirror[K, V]) cursor() *Cursor[K]                { return m.source.NewCursor(m.graph) }
func (m *collectionMirror[K, V]) track(kind readKind, k K, at int) {
	m.viewDeps.track(&m.snapshot, kind, k, at)
}

func (s *CollectionSource[K, V]) ReadLen(g *Graph) int            { return ReadLen(g, s) }
func (s *CollectionSource[K, V]) ReadKey(g *Graph, k K) (V, bool) { return ReadKey(g, s, k) }
func (s *CollectionSource[K, V]) ReadKeyAt(g *Graph, i int) K     { return ReadKeyAt(g, s, i) }
func (s *CollectionSource[K, V]) ReadAt(g *Graph, i int) (K, V)   { return ReadAt(g, s, i) }
func (s *CollectionSource[K, V]) ReadIndexOf(g *Graph, k K) int   { return ReadIndexOf(g, s, k) }
func (s *CollectionSource[K, V]) ReadRange(g *Graph, from, to int, fn func(int, K, V) bool) {
	ReadRange(g, s, from, to, fn)
}

func (s *CollectionSource[K, V]) refresh(m *collectionMirror[K, V]) {
	if m.closed {
		return
	}
	previous := m.snapshot
	s.mu.Lock()
	m.snapshot = s.latest
	if m.snapshot.orderVersion == previous.orderVersion {
		advanceOrderReaders(m.cursors, previous.end, m.snapshot.end)
	}
	changes, reset := s.readLog(m.reader, m.snapshot.end, m.scratch)
	m.queued = false
	s.trimLog()
	s.mu.Unlock()
	defer func() {
		clear(changes)
		m.scratch = changes[:0]
		if cap(m.scratch) > 4096 {
			m.scratch = nil
		}
	}()
	m.dirty(m.changes)
	for _, change := range changes {
		if change.Kind == Reset {
			reset = true
			break
		}
	}
	if reset {
		m.invalidateAll(&m.snapshot)
		return
	}
	if previous.Len() != m.snapshot.Len() {
		m.dirty(m.length)
	}
	m.invalidateChanges(&m.snapshot, changes, previous.contains)
}

// NewCursor starts at the graph's pinned version. The owner should build
// from View first and then consume changes with Next, closing on unmount.
func (s *CollectionSource[K, V]) NewCursor(g *Graph) *Cursor[K] {
	m := s.mirror(g)
	s.mu.Lock()
	r := s.registerReader(m.snapshot.end)
	s.mu.Unlock()
	if m.cursors == nil {
		m.cursors = make(map[*logReader]struct{})
	}
	m.cursors[r] = struct{}{}
	return &Cursor[K]{next: func(kind readKind) ([]Change[K], bool) {
		if _, ok := m.cursors[r]; !ok {
			return nil, false
		}
		if g.trackingDepth() != 0 {
			m.track(kind, *new(K), 0)
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		r.orderOnly = kind == readOrder
		changes, reset := s.readLog(r, m.snapshot.end, nil)
		if r.orderOnly {
			changes = orderChanges(changes)
		}
		s.trimLog()
		return changes, reset
	}, close: func() {
		delete(m.cursors, r)
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.cursors, r)
		s.trimLog()
	}}
}

// DependencyCount reports the number of live subscription nodes in g.
func (s *CollectionSource[K, V]) DependencyCount(g *Graph) int {
	_, ok := g.mirrors[s].(*collectionMirror[K, V])
	if !ok {
		return 0
	}
	return s.observerCount(g)
}

func (s *CollectionSource[K, V]) observerCount(g *Graph) int {
	m := g.mirrors[s].(*collectionMirror[K, V])
	count := len(m.keys) + len(m.positions) + len(m.indexes)
	if m.length != nil {
		count++
	}
	if m.changes != nil {
		count++
	}
	if m.order != nil {
		count++
	}
	return count
}

func (s *CollectionSource[K, V]) unsubscribe(g *Graph) {
	m := g.mirrors[s].(*collectionMirror[K, V])
	m.closed = true
	s.mu.Lock()
	s.subs = slices.DeleteFunc(s.subs, func(sub *collectionMirror[K, V]) bool { return sub == m })
	delete(s.cursors, m.reader)
	for r := range m.cursors {
		delete(s.cursors, r)
	}
	s.trimLog()
	s.mu.Unlock()
	clear(m.cursors)
	m.snapshot = Snapshot[K, V]{}
	delete(g.mirrors, s)
}
