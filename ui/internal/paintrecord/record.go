// Package paintrecord observes commands appended by the current painter.
package paintrecord

import "github.com/tangoui/tango/ui/paint"

// Mark records the start of a local command segment.
func Mark(list *paint.List) int { return len(list.Ops) }

// Since returns the commands recorded after Mark. It is valid for the rest of
// the callback, provided the list is not changed.
func Since(list *paint.List, mark int) []paint.Op { return list.Ops[mark:] }
