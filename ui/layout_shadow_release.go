//go:build !tango_dev

package ui

import "github.com/tangoui/tango/ui/internal/flexbox"

type layoutShadow struct{}

func (c *Context) checkingLayoutShadow() bool { return false }

func (c *Context) layoutBoxNode(n *node) *flexbox.Node { return &n.ln }

func (c *Context) compareLayoutShadow(_ *node, _ func()) {}
