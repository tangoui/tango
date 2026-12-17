package ui

import (
	"slices"
	"testing"
)

func TestViewRowsRerunOnlyChangedKey(t *testing.T) {
	values := NewCollection(Entry[int, string]{1, "one"}, Entry[int, string]{2, "two"}, Entry[int, string]{3, "three"})
	var runs []int
	var builds int
	d := NewDriver(func(c *Context) {
		builds++
		rows := viewRows[int, string](values, func(key int, value string) {
			runs = append(runs, key)
			Text(c, value)
		})
		for i := range rows.len(c) {
			rows.build(c, i)
		}
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	if want := []int{1, 2, 3}; !slices.Equal(runs, want) {
		t.Fatalf("mounted rows = %v, want %v", runs, want)
	}
	runs = nil
	before := builds
	values.Update(2, "updated")
	d.Frame()
	if builds != before || !slices.Equal(runs, []int{2}) {
		t.Fatalf("value change rebuilt parent %d times and rows %v", builds-before, runs)
	}
	if _, ok := d.FindText("updated"); !ok {
		t.Fatal("changed row is missing from the rendered output")
	}
}
