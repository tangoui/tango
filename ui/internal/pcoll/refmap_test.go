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
