package reactive

import "testing"

func observed(g *Graph, f func()) *Observer {
	o := g.NewObserver(0, f)
	o.Run()
	return o
}

func TestUpdateMarksOnlyKeyReaders(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	s := NewCollectionSource([]int{0, 1}, []int{0, 1})
	same := observed(g, func() { s.ReadKey(g, 1) })
	other := observed(g, func() { s.ReadAt(g, 0) })
	at := observed(g, func() { s.ReadAt(g, 1) })
	position := observed(g, func() { s.ReadKeyAt(g, 1) })
	rank := observed(g, func() { s.ReadIndexOf(g, 1) })
	s.Update(1, 42)
	g.Drain()
	if !same.Dirty() || !at.Dirty() || other.Dirty() || position.Dirty() || rank.Dirty() {
		t.Fatal("invalid update dependencies")
	}
}

func TestAppendMarksOnlyLenReaders(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	keys := make([]int, 10)
	for i := range keys {
		keys[i] = i
	}
	s := NewCollectionSource(keys, keys)
	length := observed(g, func() { s.ReadLen(g) })
	rank := observed(g, func() { s.ReadIndexOf(g, 0) })
	rows := make([]*Observer, 10)
	for i := range rows {
		rows[i] = observed(g, func() { s.ReadAt(g, i) })
	}
	s.Insert(-1, 10, 10)
	g.Drain()
	if !length.Dirty() || rank.Dirty() {
		t.Fatal("invalid append dependencies")
	}
	for i, o := range rows {
		if o.Dirty() {
			t.Fatalf("append dirtied row %d", i)
		}
	}
}

func TestInsertAtFrontMarksShiftedPositions(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	s := NewCollectionSource([]int{0, 1, 2}, []int{0, 1, 2})
	key := observed(g, func() { s.ReadKey(g, 0) })
	rank := observed(g, func() { s.ReadIndexOf(g, 0) })
	missing := observed(g, func() { s.ReadIndexOf(g, 3) })
	rows := make([]*Observer, 3)
	for i := range rows {
		rows[i] = observed(g, func() { s.ReadAt(g, i) })
	}
	s.Insert(0, 3, 3)
	g.Drain()
	if key.Dirty() || !rank.Dirty() || !missing.Dirty() {
		t.Fatal("invalid front insertion dependencies")
	}
	for i, o := range rows {
		if !o.Dirty() {
			t.Fatalf("row %d stayed clean", i)
		}
	}
}

func TestGraphReadsPinnedVersionDuringRun(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	s := NewCollectionSource([]int{0}, []int{0})
	begun, done := make(chan struct{}), make(chan struct{})
	go func() { <-begun; s.Insert(0, 1, 1); close(done) }()
	runs := 0
	o := observed(g, func() {
		n := s.ReadLen(g)
		if runs == 0 {
			close(begun)
			<-done
			g.Drain()
		}
		k, _ := s.ReadAt(g, 0)
		if n != runs+1 || k != runs {
			t.Fatalf("run %d read %d,%d", runs, n, k)
		}
		runs++
	})
	g.Drain()
	if !o.Dirty() {
		t.Fatal("update missed")
	}
	o.Run()
}

func TestReaderNodesReleasedWithObservers(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	s := NewCollectionSource[int, int](nil, nil)
	observers := make([]*Observer, 10000)
	for i := range observers {
		observers[i] = observed(g, func() { s.ReadKey(g, i) })
	}
	if n := s.DependencyCount(g); n != 10000 {
		t.Fatal(n)
	}
	for _, o := range observers {
		o.Dispose()
	}
	if n := s.DependencyCount(g); n != 0 {
		t.Fatal(n)
	}
}

func TestCursorResetAfterLag(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	s := NewCollectionSource([]int{0}, []int{0})
	c := s.NewCursor(g)
	defer c.Close()
	for i := range 4097 {
		s.Update(0, i)
	}
	if changes, reset := c.Next(); len(changes) != 0 || reset {
		t.Fatal(changes, reset)
	}
	g.Drain()
	if changes, reset := c.Next(); len(changes) != 0 || !reset {
		t.Fatal(changes, reset)
	}
	s.Update(0, 99)
	g.Drain()
	if changes, reset := c.Next(); len(changes) != 1 || reset {
		t.Fatal(changes, reset)
	}
}

func TestTwoGraphsIndependentVersions(t *testing.T) {
	g, h := NewGraph(nil), NewGraph(nil)
	defer g.Close()
	defer h.Close()
	s := NewCollectionSource([]int{0}, []int{0})
	c, d := s.NewCursor(g), s.NewCursor(h)
	defer c.Close()
	defer d.Close()
	s.Insert(0, 1, 1)
	g.Drain()
	s.Insert(0, 2, 2)
	h.Drain()
	if s.ReadLen(g) != 2 || s.ReadKeyAt(g, 0) != 1 || s.ReadLen(h) != 3 || s.ReadKeyAt(h, 0) != 2 {
		t.Fatal("versions not independent")
	}
	if changes, reset := c.Next(); reset || len(changes) != 1 || changes[0].Key != 1 {
		t.Fatal(changes, reset)
	}
	if changes, reset := d.Next(); reset || len(changes) != 2 || changes[1].Key != 2 {
		t.Fatal(changes, reset)
	}
}

func TestInsertThenRemoveLeavesReadersClean(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	s := NewCollectionSource([]int{0}, []int{0})
	o := observed(g, func() { s.ReadLen(g); s.ReadAt(g, 0); s.ReadKey(g, 1); s.ReadIndexOf(g, 0); s.ReadIndexOf(g, 1) })
	cursor := s.NewCursor(g)
	defer cursor.Close()
	s.Batch(func(b *CollectionBatch[int, int]) { b.Insert(0, 1, 1); b.Remove(1) })
	g.Drain()
	if o.Dirty() {
		t.Fatal("transient insertion dirtied readers")
	}
	if changes, reset := cursor.Next(); reset || len(changes) != 2 || changes[0].Kind != Inserted || changes[1].Kind != Removed {
		t.Fatal(changes, reset)
	}
}

func TestReaderNodesSurviveDependencyReorder(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	s := NewCollectionSource([]int{0, 1}, []int{0, 1})
	k := 0
	o := observed(g, func() { s.ReadKey(g, k); s.ReadKey(g, 1) })
	k = 1
	o.Run()
	if n := s.DependencyCount(g); n != 1 {
		t.Fatal(n)
	}
	s.Update(1, 99)
	g.Drain()
	if !o.Dirty() {
		t.Fatal("live dependency removed from mirror")
	}
}
