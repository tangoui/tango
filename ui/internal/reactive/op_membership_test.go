package reactive

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestMembershipViewsMatchSourceAfterEdits(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	start := make([]int, 250)
	for i := range start {
		start[i] = i - len(start)
	}
	source := NewCollectionSource(start, start)
	target := NewCollectionSource[int, struct{}](nil, nil)
	views := []ViewInput[int, int]{
		FilterMembership(source, target, false, nil),
		FilterMembership(source, target, true, nil),
	}
	for _, view := range views {
		g.NewObserver(0, func() { ReadLen(g, view) }).Run()
	}
	rng := rand.New(rand.NewPCG(38, 91))
	for step := range 2000 {
		if step < 120 {
			source.Move(start[step], 120)
		} else {
			randomCollectionEdit(source, rng, step)
		}
		latest := source.Latest()
		if latest.Len() > 0 {
			k := latest.KeyAt(rng.IntN(latest.Len()))
			if _, present := target.Latest().Get(k); present {
				target.Remove(k)
			} else {
				target.Insert(-1, k, struct{}{})
			}
		}
		if step%101 == 100 {
			target.Reset(nil, nil)
		}
		g.Drain()
		members := target.Latest()
		for side, view := range views {
			out := view.resolve(g).view()
			want := slices.DeleteFunc(snapshotEntries(latest), func(entry testEntry[int]) bool {
				_, present := members.Get(entry.key)
				return present != (side == 1)
			})
			if got := snapshotEntries(out); !slices.Equal(got, want) {
				t.Fatalf("step %d side %d: got %v, want %v", step, side, got, want)
			}
			for i, entry := range want {
				k, value := out.At(i)
				found, ok := out.Get(k)
				if k != entry.key || value != entry.val || !ok || found != value || out.IndexOf(k) != i || out.KeyAt(i) != k {
					t.Fatalf("step %d side %d: row %d = (%d,%d), want %v", step, side, i, k, value, entry)
				}
			}
			if len(want) >= 3 {
				got := []testEntry[int]{}
				out.Range(1, len(want)-1, func(i, key, value int) bool {
					got = append(got, testEntry[int]{key, value})
					return true
				})
				if !slices.Equal(got, want[1:len(want)-1]) {
					t.Fatalf("step %d side %d: ranged view = %v", step, side, got)
				}
			}
		}
	}
}

func TestMembershipIndexDisposalDuringSourceRefresh(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	source := NewCollectionSource([]string{"a"}, []int{1})
	keys := NewCollectionSource([]string{"a"}, []struct{}{{}})
	view := FilterMembership(source, keys, true, nil)
	observer := g.NewObserver(0, func() { ReadIndexOf(g, view, "a") })
	observer.Run()
	source.Insert(0, "b", 2)
	g.Post(observer.Dispose)
	g.Drain()
}

func TestMembershipChainReadDuringSourceRefresh(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	source := NewCollectionSource([]string{"a"}, []int{1})
	keys := NewCollectionSource([]string{"a"}, []struct{}{{}})
	view := FilterMembership(FilterMembership(source, keys, true, nil), keys, true, nil)
	g.NewObserver(0, func() { ReadLen(g, view) }).Run()
	source.Insert(0, "b", 2)
	g.Post(func() {
		if key, value := ReadAt(g, view, 0); key != "a" || value != 1 {
			t.Errorf("selected row during refresh = (%s, %d), want (a, 1)", key, value)
		}
	})
	g.Drain()
}
