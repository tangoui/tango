package reactive

import (
	"math/rand"
	"slices"
	"sync"
	"testing"
)

func TestCollectionReplayMatchesSnapshot(t *testing.T) {
	s := NewCollectionSource[int, int](nil, nil)
	cursor := s.newCursor()
	defer cursor.Close()
	r := rand.New(rand.NewSource(42))
	var expected, replayed []int
	values := map[int]int{}
	next := 0
	edit := func(b *CollectionBatch[int, int]) {
		op := r.Intn(5)
		if len(expected) == 0 {
			op = 0
		}
		switch op {
		case 0:
			i := r.Intn(len(expected) + 1)
			k := next
			next++
			values[k] = r.Int()
			expected = slices.Insert(expected, i, k)
			b.Insert(i, k, values[k])
		case 1:
			k := expected[r.Intn(len(expected))]
			values[k] = r.Int()
			b.Update(k, values[k])
		case 2:
			i := r.Intn(len(expected))
			k := expected[i]
			expected = slices.Delete(expected, i, i+1)
			delete(values, k)
			b.Remove(k)
		case 3:
			from, to := r.Intn(len(expected)), r.Intn(len(expected))
			k := expected[from]
			expected = slices.Delete(expected, from, from+1)
			expected = slices.Insert(expected, to, k)
			b.Move(k, to)
		case 4:
			k := expected[r.Intn(len(expected))]
			values[k]++
			b.Patch(k, func(v int) int { return v + 1 })
		}
	}
	for step := range 10000 {
		if step%17 == 0 {
			s.Batch(func(b *CollectionBatch[int, int]) {
				for range 4 {
					edit(b)
				}
				b.Insert(-1, -1, 1)
				b.Remove(-1)
			})
		} else if step%157 == 0 {
			slices.Reverse(expected)
			vals := make([]int, len(expected))
			for i, k := range expected {
				vals[i] = values[k]
			}
			s.Reset(expected, vals)
		} else {
			s.Batch(edit)
		}
		changes, reset := cursor.Next()
		if reset {
			t.Fatalf("unexpected lag at step %d", step)
		}
		snapshot := s.Latest()
		for _, c := range changes {
			switch c.Kind {
			case Inserted:
				replayed = slices.Insert(replayed, c.To, c.Key)
			case Removed:
				if replayed[c.From] != c.Key {
					t.Fatalf("step %d: invalid remove %+v", step, c)
				}
				replayed = slices.Delete(replayed, c.From, c.From+1)
			case Moved:
				if replayed[c.From] != c.Key {
					t.Fatalf("step %d: invalid move %+v", step, c)
				}
				replayed = slices.Delete(replayed, c.From, c.From+1)
				replayed = slices.Insert(replayed, c.To, c.Key)
			case Updated:
				if replayed[c.From] != c.Key || c.From != c.To {
					t.Fatalf("step %d: invalid update %+v", step, c)
				}
			case Reset:
				if c.From != -1 || c.To != -1 {
					t.Fatalf("invalid reset %+v", c)
				}
				replayed = replayed[:0]
				snapshot.Range(0, snapshot.Len(), func(_ int, k, v int) bool { replayed = append(replayed, k); return true })
			}
		}
		if !slices.Equal(replayed, expected) || snapshot.Len() != len(expected) {
			t.Fatalf("step %d: replay %v expected %v", step, replayed, expected)
		}
		for i, k := range expected {
			key, val := snapshot.At(i)
			got, ok := snapshot.Get(k)
			if key != k || val != values[k] || !ok || got != val || snapshot.IndexOf(k) != i {
				t.Fatalf("step %d: bad snapshot entry %d", step, i)
			}
		}
	}
}

func TestCollectionConcurrentWriters(t *testing.T) {
	s := NewCollectionSource[int, int](nil, nil)
	var wg sync.WaitGroup
	for worker := range 8 {
		wg.Go(func() {
			for j := range 1000 {
				k := worker*1000 + j
				s.Insert(-1, k, k)
				s.Patch(k, func(v int) int { return v + 1 })
			}
		})
	}
	wg.Wait()
	snapshot := s.Latest()
	if snapshot.Len() != 8000 {
		t.Fatal(snapshot.Len())
	}
	for k := range 8000 {
		v, ok := snapshot.Get(k)
		if !ok || v != k+1 {
			t.Fatal(k, v, ok)
		}
	}
}

func TestCollectionLogCompaction(t *testing.T) {
	s := NewCollectionSource([]int{0}, []int{0})
	fast, slow := s.newCursor(), s.newCursor()
	defer fast.Close()
	defer slow.Close()
	for i := range 5000 {
		s.Update(0, i)
		if changes, reset := fast.Next(); reset || len(changes) != 1 {
			t.Fatal(changes, reset)
		}
	}
	if s.log.size != 0 {
		t.Fatalf("retained %d entries", s.log.size)
	}
	if c, reset := slow.Next(); !reset || len(c) != 0 {
		t.Fatal(c, reset)
	}
	s.Update(0, 9999)
	if c, reset := slow.Next(); reset || len(c) != 1 {
		t.Fatal(c, reset)
	}
}

func TestFlatCollectionSharesOrderUntilStructuralEdit(t *testing.T) {
	keys, values := []int{1, 2, 3}, []string{"a", "b", "c"}
	src := NewCollectionSource(keys, values)
	old := src.Latest()
	keys[0], values[0] = 42, "changed outside"
	if k, v := old.At(0); k != 1 || v != "a" || old.flat.index != nil {
		t.Fatalf("position read = (%d, %q), key index exists = %t", k, v, old.flat.index != nil)
	}
	if v, ok := old.Get(2); !ok || v != "b" || old.flat.index == nil {
		t.Fatalf("key read = (%q, %t), key index exists = %t", v, ok, old.flat.index != nil)
	}
	src.Update(2, "edited")
	edited := src.Latest()
	if edited.flat != old.flat {
		t.Fatal("value edit allocated a new order")
	}
	src.Batch(func(batch *CollectionBatch[int, string]) {
		batch.Patch(2, func(v string) string { return v + " again" })
		batch.Patch(2, func(v string) string { return v + " before move" })
		batch.Move(2, 0)
		batch.Update(3, "after move")
	})
	next := src.Latest()
	if next.flat != nil {
		t.Fatal("structural edit did not materialize the order")
	}
	if k, v := next.At(0); k != 2 || v != "edited again before move" {
		t.Fatalf("moved row = (%d, %q)", k, v)
	}
	if v, ok := next.Get(3); !ok || v != "after move" {
		t.Fatalf("update after move = (%q, %t)", v, ok)
	}
	for _, check := range []struct {
		snapshot Snapshot[int, string]
		value    string
	}{{old, "b"}, {edited, "edited"}} {
		if k, v := check.snapshot.At(1); k != 2 || v != check.value {
			t.Fatalf("prior row = (%d, %q), want (2, %q)", k, v, check.value)
		}
	}
}

func TestBulkResetRejectsDuplicatesAndRetainsSnapshots(t *testing.T) {
	const n = 1024
	keys, values := make([]int, n), make([]int, n)
	for i := range n {
		keys[i], values[i] = i, i*2
	}
	src := NewCollectionSource(keys, values)
	original := src.Latest()
	keys[n-1] = keys[0]
	func() {
		defer func() {
			if recover() != "reactive: duplicate collection key" {
				t.Fatal("bulk Reset must reject duplicate keys")
			}
		}()
		src.Reset(keys, values)
	}()
	if got := src.Latest(); got.version != original.version || got.Len() != n {
		t.Fatalf("failed Reset published version %d with %d entries", got.version, got.Len())
	}
	keys[n-1] = n
	values[n-1] = n * 2
	src.Reset(keys, values)
	src.Move(n, 0)
	src.Update(n, -1)
	if k, v := src.Latest().At(0); k != n || v != -1 {
		t.Fatalf("after bulk Reset and edits, first row = (%d, %d)", k, v)
	}
	if k, v := original.At(n - 1); k != n-1 || v != (n-1)*2 {
		t.Fatalf("original last row = (%d, %d)", k, v)
	}
}
