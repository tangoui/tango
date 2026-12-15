//go:build tango_dev

package ui

import (
	"fmt"
	"hash/maphash"
	"log"
	"runtime"
	"sync"
	"time"
)

type purityScope struct {
	site string
}

type purityState struct {
	targeted, cascadeReported bool
	next                      time.Time
	cursor                    int
	scope                     *rscope
	signature                 uint64
}

var purityReport func(site string)
var reportedPuritySites sync.Map

func recordScopeSite(s *rscope) {
	if s.purity.site != "" {
		return
	}
	if _, file, line, ok := runtime.Caller(2); ok {
		s.purity.site = fmt.Sprintf("%s:%d", file, line)
	}
}

func (r *Runner) beginPurityFrame(targeted bool) {
	state := &r.purity
	state.targeted = targeted
	if state.next.IsZero() {
		state.next = r.c.now.Add(time.Second)
	}
}

func (r *Runner) purityProbe() bool {
	state := &r.purity
	if !state.targeted || r.c.now.Before(state.next) {
		return false
	}
	state.next = r.c.now.Add(time.Second)
	var candidates []*rscope
	var collect func(*rscope)
	collect = func(s *rscope) {
		if s.obs.Dirty() {
			return
		}
		if s.parent != nil {
			candidates = append(candidates, s)
		}
		for _, child := range s.kids {
			collect(child)
		}
	}
	collect(r.c.rootScope)
	if len(candidates) == 0 {
		return false
	}
	s := candidates[state.cursor%len(candidates)]
	state.cursor++
	state.scope, state.signature = s, scopeSignature(s)
	s.obs.MarkDirty()
	return true
}

func (r *Runner) finishPurityFrame(rounds int) {
	state := &r.purity
	if rounds == 3 && !state.cascadeReported && r.c.graph.HasPendingWork() {
		state.cascadeReported = true
		log.Print("tango: reactive cascade reached the three-round frame limit")
	}
	s := state.scope
	state.scope = nil
	if s == nil || s.disposed || s.purity.site == "" || scopeSignature(s) == state.signature {
		return
	}
	site := s.purity.site
	if _, seen := reportedPuritySites.LoadOrStore(site, struct{}{}); seen {
		return
	}
	if purityReport != nil {
		purityReport(site)
		return
	}
	log.Printf("tango: scope at %s read state outside signals", site)
}

func scopeSignature(s *rscope) uint64 {
	var h maphash.Hash
	h.SetSeed(seed)
	var visit func(*node)
	visit = func(n *node) {
		writeIDPart(&h, uint64(n.id))
		writeIDPart(&h, uint64(len(n.kind)))
		h.WriteString(n.kind)
		writeIDPart(&h, uint64(len(n.label)))
		h.WriteString(n.label)
		writeIDPart(&h, uint64(len(n.kids)))
		for _, child := range n.kids {
			visit(child)
		}
	}
	for _, n := range s.tops {
		visit(n)
	}
	return h.Sum64()
}
