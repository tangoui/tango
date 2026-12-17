//go:build !tango_dev

package ui

import "github.com/tangoui/tango/ui/internal/reactive"

func checkOperatorConstruction(string)    {}
func reportOperatorCycle(*reactive.Graph) {}
