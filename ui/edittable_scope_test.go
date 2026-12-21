package ui

import "testing"

func TestCellEditorActivationLeavesPageScopeClean(t *testing.T) {
	rows := b4dRows()
	var table *CellEditorTableW[b4dRow]
	d := driver(func(c *Context) {
		Text(c, "Sibling")
		table = CellEditorTable(c, b4dCols(), &rows).RowKey(func(row b4dRow) string { return row.ID }).Show()
	})
	defer d.Runner().Close()
	d.Frame()
	root := d.r.c.rootScope
	before := root.runs
	b4dDoubleClick(d, mustFindText(t, d, "Alice").Center())
	if key, _ := table.EditingCell(); key != "a" {
		t.Fatalf("editing row = %q, want a", key)
	}
	if runs := root.runs - before; runs != 0 {
		t.Errorf("opening the editor ran the page scope %d times, want 0", runs)
	}
}
