package ui

import (
	"testing"
)

// A rebuilt node keeps its Button object but not the paint placement that
// an earlier build declared, for example a sticky table header.
func TestResetNodeClearsColdPlacement(t *testing.T) {
	c := &Context{}
	n := &node{}
	b := new(ButtonW)
	n.coldBlock().buttonWidget = b
	n.coldBlock().paintOffsetY = func() float32 { return 10 }
	c.resetNode(n)
	if n.paintOffset() != nil {
		t.Fatal("paint offset survived the rebuild")
	}
	if n.cold == nil || n.cold.buttonWidget != b {
		t.Fatal("button object was not retained")
	}
}
