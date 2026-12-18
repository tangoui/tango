package pcoll

import "testing"

func TestRefMapLooksUpByValue(t *testing.T) {
	key, same := "row", "row"
	var empty RefMap[string, int]
	first := empty.Set(&key, 1)
	second := first.Set(&same, 2)
	if got, ok := first.Get(same); !ok || got != 1 {
		t.Fatal(got, ok)
	}
	if got, ok := second.Get(key); !ok || got != 2 || second.Len() != 1 {
		t.Fatal(got, ok, second.Len())
	}
	if removed := second.Delete(&key); removed.Len() != 0 || first.Len() != 1 {
		t.Fatal(removed.Len(), first.Len())
	}
}

func TestRefMapCompactKeepsSnapshotsImmutable(t *testing.T) {
	var empty RefMap[int, int]
	edit := empty.Edit()
	for i := range 1000 {
		edit.Set(new(i), i)
	}
	first := edit.FreezeCompact()
	edit = first.Edit()
	for i := range 500 {
		edit.Set(new(i), -i)
	}
	second := edit.FreezeCompact()
	for i := range 1000 {
		if got, ok := first.Get(i); !ok || got != i {
			t.Fatalf("first.Get(%d) = %d, %t", i, got, ok)
		}
		want := i
		if i < 500 {
			want = -i
		}
		if got, ok := second.Get(i); !ok || got != want {
			t.Fatalf("second.Get(%d) = %d, %t, want %d", i, got, ok, want)
		}
	}
}

// Exercise the terminal collision bucket without relying on random hash
// collisions. It must hold more than bucketSize entries and remain immutable
// when edited.
func TestPackedHashCollisionVersions(t *testing.T) {
	var root *hashNode[int, int]
	for i := range 40 {
		root, _ = setHashNode(root, binding[int, int]{i, i}, 0, 64, directKey[int]{}, nil)
	}
	old := root
	for i := range 39 {
		var removed bool
		root, removed = deleteHashNode(root, i, 0, 64, directKey[int]{}, nil)
		if !removed {
			t.Fatalf("missing key %d", i)
		}
	}
	if root.bitmap != 0 || len(root.entries) != 1 || root.entries[0] != (binding[int, int]{39, 39}) {
		t.Fatalf("invalid collision bucket: %+v", root)
	}
	if len(old.entries) != 40 {
		t.Fatalf("old collision bucket has %d entries", len(old.entries))
	}
}
