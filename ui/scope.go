package ui

import "github.com/tangoui/tango/ui/internal/reactive"

type rscope struct {
	obs              *reactive.Observer
	ns               ID
	counters         map[ID]int
	nodes, nextNodes map[ID]*node
	runs             uint64
}

func (r *Runner) markAllDirty() {
	r.c.rootScope.obs.MarkDirty()
}

func (r *Runner) walkRound() bool {
	c := r.c
	c.graph.Drain()
	var scratch [1]*reactive.Observer
	if len(c.graph.TakeDirtyInto(scratch[:])) == 0 {
		return false
	}
	r.resetBuild()
	c.running = true
	defer func() { c.running = false }()
	c.rootScope.obs.Run()
	return true
}
