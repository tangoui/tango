package ui

import (
	"strconv"
	"testing"

	"github.com/tangoui/tango/ui/input"
)

func TestTransferOfMoveOneOf100k(t *testing.T) {
	const n = 100_000
	items := make([]Entry[string, TransferItem], n)
	for i := range items {
		key := strconv.Itoa(i)
		items[i] = Entry[string, TransferItem]{key, TransferItem{Key: key, Title: "Item " + key}}
	}
	source := NewCollection(items...)
	target := NewCollection[string, struct{}]()
	rendered := 0
	var transfer *TransferW
	d := NewDriver(func(c *Context) {
		transfer = TransferOf(c, source, target).Actions("Move right", "Move left").Render(func(o Option) {
			rendered++
			Text(c, o.Label)
		})
		transfer.Changed()
	}, DriverOptions{Width: 800, Height: 440})
	defer d.Runner().Close()
	d.Settle()
	var unchanged *rscope
	for _, hit := range d.r.c.hits {
		if hit.label == "Item 1" {
			unchanged = d.r.c.owner[hit.id]
			break
		}
	}
	if unchanged == nil {
		t.Fatal("second visible item has no build scope")
	}
	before := unchanged.runs
	rendered = 0
	d.ClickLabel("Item 0")
	if got := transfer.Checked(0); len(got) != 1 || got[0] != "0" {
		t.Fatalf("left checks = %v", got)
	}
	if unchanged.runs != before {
		t.Fatal("checking the first item rebuilt the second row")
	}
	if rendered > 6 {
		t.Fatalf("checking one item rendered %d row contents", rendered)
	}
	rendered = 0
	d.ClickLabel("Move right")
	if got := target.Peek(); len(got) != 1 || got[0].Key != "0" || len(transfer.Checked(0)) != 0 {
		t.Fatalf("target = %v, left checks = %v", got, transfer.Checked(0))
	}
	if rendered > 12 {
		t.Fatalf("moving one item rendered %d row contents", rendered)
	}
}

func TestVirtualSelectOfFilterIncremental(t *testing.T) {
	options := NewCollection(Entry[string, Option]{"a", Option{Label: "Alpha", Value: "a"}}, Entry[string, Option]{"b", Option{Label: "Beta", Value: "b"}}, Entry[string, Option]{"c", Option{Label: "Gamma", Value: "c"}})
	selected := NewSignal("")
	calls := 0
	d := NewDriver(func(c *Context) {
		VirtualSelectOf(c, selected, options).Filterable().FilterMethod(func(q string, o Option) bool {
			calls++
			return o.Label == q
		}).Open()
	}, DriverOptions{Width: 500, Height: 400})
	defer d.Runner().Close()
	d.Settle()
	d.Key(input.KeyDown, 0)
	d.Type("Alpha")
	d.Settle()
	calls = 0
	options.Update("b", Option{Label: "Alpha", Value: "b"})
	d.Settle()
	if calls != 1 {
		t.Fatalf("updating one option evaluated the predicate %d times", calls)
	}
}

func TestAvatarGroupItemsOfBuildsOnlyShown(t *testing.T) {
	built := 0
	items := make([]Entry[string, AvatarItem], 100_000)
	for i := range items {
		key := strconv.Itoa(i)
		items[i] = Entry[string, AvatarItem]{key, func(c *Context) {
			built++
			Avatar(c, key)
		}}
	}
	avatars := NewCollection(items...)
	d := NewDriver(func(c *Context) {
		AvatarGroup(c).Max(3).MaxPopover(false, "", "").ItemsOf(avatars)
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	if built != 3 {
		t.Fatalf("built %d avatars, want 3", built)
	}
	if _, ok := d.FindText("+99997"); !ok {
		t.Fatal("avatar overflow count is missing")
	}
}
