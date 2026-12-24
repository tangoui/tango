package ui

import (
	"reflect"
	"slices"
	"sync/atomic"
	"time"

	"github.com/tangoui/tango/ui/internal/reactive"
	"github.com/tangoui/tango/ui/internal/scopewake"
	"github.com/tangoui/tango/ui/theme"
)

type rscope struct {
	context          *Context
	obs              *reactive.Observer
	parent           *rscope
	kids             []*rscope
	kidByID          map[ID]*rscope
	ns               ID
	host             *node
	slot             *scopeSlot
	tops             []*node
	scratch          []*node
	counters         map[ID]int
	nodes, nextNodes map[ID]*node
	entry            scopeEntry
	log              scopeLog
	depth            int
	runs, mountedAt  uint64
	stats            *scopeStats // enabled on the root scope by work-count tests
	body             func()
	props            any
	inputReads       inputReads
	nodeReads        []nodeRead
	purity           purityScope
	hooks            []hookSlot
	hookIndex        int
	schedule         scopeSchedule
	wake             func()
	modelWakes       map[ID]modelWake
	wakeRetired      atomic.Bool
	inline           bool
	closure          bool
	interactive      bool
	usesState        bool
	disposed         bool
	// building is set while the body runs; tops still describe the previous
	// output until the scope commits.
	building bool
}

type scopeSlot struct {
	at int
	s  *rscope
}

// A stack of empty buffers covers successive nested short-lived siblings.
// The scope itself has a distinct lifetime because retained state can refer
// to a disposed scope after its output has folded into the parent.
type foldedClosureBuffers struct {
	obs              *reactive.Observer
	slot             *scopeSlot
	counters         map[ID]int
	nodes, nextNodes map[ID]*node
	tops             []*node
}

const maxFoldedClosureBuffers = 16

type scopeEntry struct {
	env            *env
	th             *theme.Theme
	rtl            bool
	disabledDepth  int
	itemStatus     string
	avatarOverflow *avatarGroupOverflow
	overlay        ID
	navCfg         navConfig
	hasNavCfg      bool
	external       any
	proLayout      *proLayoutCtx
}

func (c *Context) scopeEntry() scopeEntry {
	e := scopeEntry{
		env: c.env, th: c.Theme, rtl: c.dir.rtl, disabledDepth: c.disabledDepth,
		itemStatus: c.itemStatus, avatarOverflow: c.avatarOverflow, overlay: c.curOverlay,
	}
	if cfg := c.navConfig(); cfg != nil {
		e.navCfg, e.hasNavCfg = *cfg, true
	}
	if capture := scopewake.Capture; capture != nil {
		e.external = capture(c)
	}
	if entry := c.states[proLayoutCtxKey]; entry != nil {
		if route := entry.v.(*proLayoutCtx); route.depth != 0 {
			snapshot := *route
			e.proLayout = &snapshot
		}
	}
	return e
}

func (c *Context) useScopeEntry(e scopeEntry) {
	c.env, c.Theme, c.dir.rtl = e.env, e.th, e.rtl
	c.disabledDepth, c.itemStatus = e.disabledDepth, e.itemStatus
	c.avatarOverflow, c.curOverlay = e.avatarOverflow, e.overlay
}

func (e scopeEntry) equal(other scopeEntry) bool {
	return e.env == other.env && e.th == other.th && e.rtl == other.rtl &&
		(e.disabledDepth > 0) == (other.disabledDepth > 0) &&
		e.itemStatus == other.itemStatus && e.avatarOverflow == other.avatarOverflow &&
		e.overlay == other.overlay && e.hasNavCfg == other.hasNavCfg && reflect.DeepEqual(e.external, other.external) &&
		reflect.DeepEqual(e.proLayout, other.proLayout) &&
		(!e.hasNavCfg || reflect.DeepEqual(e.navCfg, other.navCfg))
}

func (c *Context) childScope(id ID) *rscope {
	if c.owner == nil {
		c.owner = make(map[ID]*rscope)
	}
	parent := c.rs
	s := c.ensureChildScope(parent, id)
	s.mountedAt = parent.runs
	parent.kids = append(parent.kids, s)
	return s
}

func (c *Context) ensureChildScope(parent *rscope, id ID) *rscope {
	stats := c.scopeMountStats
	if stats != nil {
		stats.ensureChildScope++
	}
	s := parent.kidByID[id]
	if s == nil {
		s = &rscope{context: c, parent: parent, ns: id, depth: parent.depth + 1}
		if n := len(c.foldedBuffers); n != 0 {
			spare := c.foldedBuffers[n-1]
			c.foldedBuffers[n-1] = foldedClosureBuffers{}
			c.foldedBuffers = c.foldedBuffers[:n-1]
			s.obs, s.slot, s.counters = spare.obs, spare.slot, spare.counters
			s.nodes, s.nextNodes, s.tops = spare.nodes, spare.nextNodes, spare.tops
			s.obs.ReuseTask(s.depth, s)
		} else {
			if stats != nil {
				stats.newObserver++
			}
			s.obs = c.graph.NewTaskObserver(s.depth, s)
		}
		if parent.kidByID == nil {
			parent.kidByID = make(map[ID]*rscope)
		}
		parent.kidByID[id] = s
	}
	return s
}

func (s *rscope) RunObserver() { s.context.runScope(s) }

func (c *Context) mountScope(s *rscope, entry scopeEntry) {
	stats := c.scopeMountStats
	if stats != nil {
		stats.mountScope++
	}
	if s.slot == nil {
		if stats != nil {
			stats.newSlots++
		}
		s.slot = new(scopeSlot)
	}
	s.host, s.entry = c.cur, entry
	*s.slot = scopeSlot{at: len(c.cur.kids), s: s}
	c.cur.slots = append(c.cur.slots, s.slot)
	c.record(logEntry{child: s})
}

func (c *Context) closureScope(n *node, fn func()) {
	id := n.id
	if prior := c.rs.kidByID[id]; prior != nil && prior.mountedAt == c.rs.runs {
		id = hashID(id, "body", len(n.slots))
	}
	c.mountClosure(n, id, fn)
}

func (c *Context) mountClosure(n *node, id ID, fn func()) {
	if fn == nil {
		return
	}
	if c.recording == nil || c.inlineAssembly != 0 {
		c.inlineBody(n, fn)
		return
	}
	prev := c.cur
	c.cur = n
	defer func() { c.cur = prev }()
	s := c.childScope(id)
	firstRun := s.runs == 0
	s.body, s.closure, s.inline = fn, true, true
	log := c.recording
	c.mountScope(s, c.scopeEntry())
	s.obs.Run()
	if s.canFoldClosure() {
		// Nothing queued a deferred build and no reader or registration
		// survived. Fold the output before building the next sibling.
		tail := len(c.ranScopes) - 1
		entry := len(log.entries) - 1
		if tail >= 0 && c.ranScopes[tail] == s && entry >= 0 && log.entries[entry].child == s {
			c.ranScopes[tail] = nil
			c.ranScopes = c.ranScopes[:tail]
			tail = len(c.roundScopes) - 1
			c.roundScopes[tail] = nil
			c.roundScopes = c.roundScopes[:tail]
			parent := s.parent
			parent.kids[len(parent.kids)-1] = nil
			parent.kids = parent.kids[:len(parent.kids)-1]
			log.entries[entry] = logEntry{}
			log.entries = log.entries[:entry]
			c.foldClosure(s, firstRun)
		}
	}
}

func (s *rscope) retainOutput(c *Context, oldHost *node, offset int) {
	host := s.host
	host.kids = append(host.kids, s.tops...)
	c.touchLayout(host)
	for i, n := range s.tops {
		n.parent, n.ordinal = host, s.slot.at+i
	}
	s.retainSlots(oldHost, host, offset)
}

func (s *rscope) retainSlots(oldHost, host *node, offset int) {
	for _, child := range s.kids {
		if child.host != oldHost {
			continue
		}
		child.host = host
		child.slot.at += offset
		host.slots = append(host.slots, child.slot)
		child.retainSlots(oldHost, host, offset)
	}
}

func (c *Context) beginScope(s *rscope) {
	c.clearInputReads(s)
	c.clearNodeReads(s)
	s.hookIndex = 0
	s.interactive, s.usesState = false, false
	s.runs++
	if stats := c.rootScope.stats; stats != nil {
		stats.scopes++
	}
	s.log.clear()
	c.recording = &s.log
	clear(s.kids)
	s.kids = s.kids[:0]
	clear(s.counters)
	c.rs = s
	c.beginNodeReuse()
	if len(s.kidByID) != 0 || s.parent != nil {
		c.ranScopes = append(c.ranScopes, s)
		c.roundScopes = append(c.roundScopes, s)
	}
}

func (c *Context) runScope(s *rscope) {
	previousSchedule := c.takeSchedule()
	defer c.finishScopeSchedule(s, previousSchedule, true)
	inline := s.inline
	s.inline = false
	prev, cur, id := c.rs, c.cur, c.scope
	assembly := c.inlineAssembly
	recording := c.recording
	c.cur, c.scope = s.host, s.ns
	c.inlineAssembly = 0
	defer func() {
		c.rs, c.cur, c.scope = prev, cur, id
		c.recording = recording
		c.inlineAssembly = assembly
	}()
	s.building = true
	defer func() { s.building = false }()
	if inline {
		c.beginScope(s)
		s.body()
		clear(s.tops)
		s.tops = append(s.tops[:0], s.host.kids[s.slot.at:]...)
		return
	}

	entry := c.scopeEntry()
	c.useScopeEntry(s.entry)
	defer c.useScopeEntry(entry)
	if restore := scopewake.Restore; restore != nil {
		defer restore(s.entry.external)()
	}
	if s.entry.proLayout != nil {
		route := proLayoutContext(c)
		saved := *route
		*route = *s.entry.proLayout
		defer func() { *route = saved }()
	}
	if s.entry.hasNavCfg {
		stack := c.navConfigs()
		depth := len(stack.frames)
		stack.frames = append(stack.frames, s.entry.navCfg)
		defer func() { stack.frames = stack.frames[:depth] }()
	}
	host := s.host
	kids, slots := host.kids, host.slots
	prevHost, prevAt := c.buildHost, c.buildAt
	c.buildHost, c.buildAt = host, s.slot.at
	clear(s.scratch)
	host.kids, host.slots = s.scratch[:0], nil
	defer func() { c.buildHost, c.buildAt = prevHost, prevAt }()
	c.beginScope(s)
	s.body()
	s.commitOutput(kids, slots)
	c.touchLayout(host)
}

type scopeSchedule struct {
	animating, transitioning bool
	wake, damagedWake        time.Time
}

func (s *scopeSchedule) merge(other scopeSchedule) {
	s.animating = s.animating || other.animating
	s.transitioning = s.transitioning || other.transitioning
	if s.wake.IsZero() || (!other.wake.IsZero() && other.wake.Before(s.wake)) {
		s.wake = other.wake
	}
	if s.damagedWake.IsZero() || (!other.damagedWake.IsZero() && other.damagedWake.Before(s.damagedWake)) {
		s.damagedWake = other.damagedWake
	}
}

func (c *Context) takeSchedule() scopeSchedule {
	s := scopeSchedule{c.animating, c.transitioning, c.wakeAt, c.wakeAtDamaged}
	c.useSchedule(scopeSchedule{})
	return s
}

func (c *Context) useSchedule(s scopeSchedule) {
	c.animating, c.transitioning, c.wakeAt, c.wakeAtDamaged = s.animating, s.transitioning, s.wake, s.damagedWake
}

func (c *Context) finishScopeSchedule(s *rscope, previous scopeSchedule, replace bool) {
	current := c.takeSchedule()
	if replace {
		s.schedule = current
	} else {
		s.schedule.merge(current)
	}
	c.useSchedule(previous)
}

func (s *rscope) dirtyWhenScheduled(now time.Time) {
	if s.schedule.due(now) {
		s.obs.MarkDirty()
	}
	for _, child := range s.kids {
		child.dirtyWhenScheduled(now)
	}
}

func (s scopeSchedule) due(now time.Time) bool {
	return s.animating || s.transitioning ||
		(!s.wake.IsZero() && !now.Before(s.wake)) ||
		(!s.damagedWake.IsZero() && !now.Before(s.damagedWake))
}

func (s *rscope) mergeSchedule(sum *scopeSchedule) {
	sum.merge(s.schedule)
	for _, child := range s.kids {
		child.mergeSchedule(sum)
	}
}

func (c *Context) mergeScopeSchedules() {
	s := c.takeSchedule()
	c.rootScope.mergeSchedule(&s)
	c.useSchedule(s)
}

func (s *rscope) commitOutput(kids []*node, slots []*scopeSlot) {
	host := s.host
	at, oldCount := s.slot.at, len(s.tops)
	s.scratch = host.kids
	newSlots := host.slots
	delta := len(s.scratch) - oldCount
	if delta == 0 {
		copy(kids[at:at+oldCount], s.scratch)
		host.kids = kids
	} else {
		host.kids = slices.Replace(kids, at, at+oldCount, s.scratch...)
		for index := at + len(s.scratch); index < len(host.kids); index++ {
			host.kids[index].ordinal = index
		}
	}
	clear(s.tops)
	s.tops = append(s.tops[:0], s.scratch...)
	host.slots = slots
	if delta != 0 || len(s.kidByID) != 0 {
		start := slices.Index(slots, s.slot) + 1
		end := start
		for end < len(slots) && slots[end].s.descendsFrom(s) {
			end++
		}
		for _, slot := range newSlots {
			slot.at += at
		}
		if delta != 0 {
			for _, slot := range slots[end:] {
				slot.at += delta
			}
		}
		host.slots = slices.Replace(slots, start, end, newSlots...)
	}
	// Stop at an ancestor that is rebuilding: it recomputes its tops from the
	// host when its own body finishes, and its previous tops must stay intact.
	for p := s.parent; p != nil && p.host == host && !p.building; p = p.parent {
		start := p.slot.at
		clear(p.tops)
		p.tops = append(p.tops[:0], host.kids[start:start+len(p.tops)+delta]...)
	}
}

func (s *rscope) descendsFrom(parent *rscope) bool {
	for p := s.parent; p != nil; p = p.parent {
		if p == parent {
			return true
		}
	}
	return false
}

func (s *rscope) dispose(c *Context) {
	c.retireDeferredNodes(s, s.nodes)
	c.retireDeferredNodes(s, s.nextNodes)
	s.disposed = true
	s.wakeRetired.Store(true)
	for _, view := range s.modelWakes {
		view.cancel()
	}
	s.modelWakes = nil
	c.clearInputReads(s)
	c.clearNodeReads(s)
	for _, child := range s.kidByID {
		child.dispose(c)
	}
	s.obs.Dispose()
	s.releaseHooks(c)
	s.kids, s.kidByID = nil, nil
	s.nodes, s.nextNodes = nil, nil
	s.tops, s.scratch = nil, nil
	s.log.entries = nil
	s.host, s.slot, s.body = nil, nil, nil
	s.context = nil
}

func (s *rscope) canFoldClosure() bool {
	return s.closure && !s.interactive && !s.usesState && s.wake == nil &&
		len(s.hooks) == 0 && len(s.kidByID) == 0 &&
		len(s.nodeReads) == 0 && s.inputReads == 0 && s.schedule == (scopeSchedule{}) &&
		!s.obs.HasSources() && !s.obs.Dirty() &&
		!slices.ContainsFunc(s.log.entries, func(entry logEntry) bool {
			return entry.child == nil || !entry.child.disposed
		})
}

func (c *Context) foldClosure(s *rscope, firstRun bool) {
	parent := s.parent
	if len(s.nextNodes) != 0 && parent.nextNodes == nil {
		parent.nextNodes = make(map[ID]*node, len(s.nextNodes))
	}
	for id, n := range s.nextNodes {
		n.rs = parent
		parent.nextNodes[id] = n
	}
	s.host.slots = slices.DeleteFunc(s.host.slots, func(slot *scopeSlot) bool { return slot == s.slot })
	delete(parent.kidByID, s.ns)
	// A freshly mounted observer has never been in a dirty batch. In this
	// path the scope has also been removed from the current build's logs.
	if firstRun && len(c.foldedBuffers) < maxFoldedClosureBuffers && len(s.counters) <= 32 && len(s.nextNodes) <= 32 {
		clear(s.counters)
		clear(s.nodes)
		clear(s.nextNodes)
		clear(s.tops)
		*s.slot = scopeSlot{}
		c.foldedBuffers = append(c.foldedBuffers, foldedClosureBuffers{s.obs, s.slot, s.counters, s.nodes, s.nextNodes, s.tops[:0]})
		s.dispose(c)
		s.obs = reactive.DisposedObserver()
		s.counters = nil
		return
	}
	s.dispose(c)
}

func (s *rscope) markDirty() {
	s.obs.MarkDirty()
	for _, child := range s.kids {
		child.markDirty()
	}
}

func (r *Runner) markAllDirty() {
	r.c.rootScope.markDirty()
}

func (r *Runner) walkRound() bool {
	c := r.c
	c.graph.Drain()
	var scratch [1]*reactive.Observer
	batch := c.graph.TakeDirtyInto(scratch[:])
	probed := r.purityProbe()
	var pending *reactive.Observer
	buildCount := 0
	for _, observer := range batch {
		if c.layoutMeasureNodes[observer] || c.paintObservers[observer] || observer == c.fullPaintObserver {
			observer.Run()
			continue
		}
		if h := c.effects[observer]; h != nil {
			c.queueEffect(h)
		} else {
			buildCount++
			pending = observer
		}
	}
	if buildCount == 0 && !probed {
		return false
	}
	stats := c.rootScope.stats
	var before int
	if stats != nil {
		before = c.scopeBuildNodes()
	}
	replay := c.hasScopeRegistrations || probed || buildCount != 1
	r.resetBuild()
	c.running = true
	defer func() { c.running, c.recording = false, nil }()
	runs := c.rootScope.runs
	if replay {
		c.walkScope(c.rootScope)
	} else {
		pending.Run()
	}
	if c.rootScope.runs == runs {
		r.finishBuild()
	}
	if stats != nil {
		stats.nodes += c.scopeBuildNodes() - before
	}
	if c.rootScope.runs != runs {
		c.rootScope.finishHooks(c)
		c.rootScope.pruneModelWakes()
	}
	for _, s := range c.ranScopes {
		if s != c.rootScope {
			s.finishHooks(c)
			s.pruneModelWakes()
		}
		for id, child := range s.kidByID {
			if child.mountedAt != s.runs {
				child.dispose(c)
				delete(s.kidByID, id)
			}
		}
	}
	var folded map[*rscope]struct{}
	for i := len(c.ranScopes) - 1; i >= 0; i-- {
		s := c.ranScopes[i]
		if s.canFoldClosure() {
			if folded == nil {
				folded = make(map[*rscope]struct{})
			}
			folded[s.parent] = struct{}{}
			c.foldClosure(s, false)
		}
	}
	for parent := range folded {
		if parent.disposed {
			continue
		}
		parent.kids = slices.DeleteFunc(parent.kids, func(child *rscope) bool { return child.disposed })
		parent.log.pruneDisposedChildren()
	}
	if c.rootScope.runs != runs {
		c.retireDeferredNodes(c.rootScope, c.rootScope.nodes)
	}
	for _, s := range c.ranScopes {
		if !s.disposed {
			c.retireDeferredNodes(s, s.nodes)
		}
	}
	c.roundScopes = slices.DeleteFunc(c.roundScopes, func(scope *rscope) bool { return scope.disposed })
	clear(c.ranScopes)
	c.ranScopes = c.ranScopes[:0]
	if !c.hasChildScopes() {
		c.owner = nil
	}
	return true
}
