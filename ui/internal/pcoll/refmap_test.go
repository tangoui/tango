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
