package ui

import (
	"fmt"
	"testing"
)

func TestVirtualTableRenderSignalRebuildsOnlyItsCell(t *testing.T) {
	value := NewSignal("before")
	var calls int
	d := NewDriver(func(c *Context) {
		columns := make([]TableColumn, 3)
		for i := range columns {
			columns[i] = TableColumn{Key: fmt.Sprint(i), Title: fmt.Sprint(i), Width: 120, Render: func(row int) {
				calls++
				if row == 0 && i == 1 {
					Text(c, value.Get(c))
				} else {
					Text(c, fmt.Sprintf("row %d col %d", row, i))
				}
			}}
		}
		Table(c, columns, 100000).Virtual().RowHeight(40).HeaderHeight(40).ScrollY(240).Show()
	}, DriverOptions{Width: 500, Height: 400})
	t.Cleanup(d.Runner().Close)
	d.Settle()
	if calls <= 1 {
		t.Fatal("table did not build multiple cells")
	}
	calls = 0
	value.Set("after")
	d.Frame()
	if _, ok := d.FindText("after"); !ok || calls != 1 {
		t.Fatalf("signal changed cell: updated=%v, render calls=%d, want one", ok, calls)
	}
}

func TestTableSortLeavesPageScopeClean(t *testing.T) {
	sort := NewSignal(SortState{})
	var tableID ID
	d := NewDriver(func(c *Context) {
		Text(c, "Page sibling")
		tableID = Table(c, ageCols([]int{30, 10, 20}), 3).Sort(sort).Show().ID()
	}, DriverOptions{Width: 800, Height: 600})
	defer d.Runner().Close()
	d.Settle()

	c := d.Runner().c
	rootRuns := c.rootScope.runs
	target, ok := d.Find("年龄")
	if !ok {
		t.Fatal("missing sort control")
	}
	d.Click(target.Center())
	if got := sort.Peek(); got.Column != "age" || got.Order != SortAsc {
		t.Fatalf("sort state = %+v, want age ascending", got)
	}
	after := c.rootScope.runs
	if after != rootRuns {
		t.Errorf("sorting table %v ran page scope %d times, want 0", tableID, after-rootRuns)
	}
}

func TestSharedSignalReadOnce(t *testing.T) {
	value := NewSignal(1)
	var page, child int
	d := NewDriver(func(c *Context) {
		page++
		_ = value.Get(c)
		Scope(c, "child", func() {
			child++
			_ = value.Get(c)
		})
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	page, child = 0, 0
	value.Set(2)
	d.Frame()
	if page != 1 || child != 1 {
		t.Fatalf("page and child runs = %d and %d, want 1 each", page, child)
	}
}
