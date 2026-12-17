package ui

import "sort"

const (
	heightLeafSize   = 32
	heightBranchSize = 16
)

// heightIndex is a B+ tree ordered by row position. Leaves store keyed
// heights, and branch pages cache cumulative child counts and height sums.
type heightIndex struct {
	root *heightPage
}

type heightPage struct {
	leaf   *heightLeaf
	branch *heightBranch
	n      int
	count  int
	sum    float64
}

type heightLeaf struct {
	keys    [heightLeafSize + 1]any
	heights [heightLeafSize + 1]float32
}

type heightBranch struct {
	children [heightBranchSize + 1]*heightPage
	counts   [heightBranchSize + 1]int
	sums     [heightBranchSize + 1]float64
}

func (h *heightIndex) len() int {
	if h.root == nil {
		return 0
	}
	return h.root.count
}

func (h *heightIndex) set(key any, at int, height float32) {
	if at < 0 || at >= h.len() {
		panic("ui: height index position out of range")
	}
	h.root.set(at, key, height)
}

func (p *heightPage) set(at int, key any, height float32) float64 {
	if p.leaf != nil {
		delta := float64(height) - float64(p.leaf.heights[at])
		p.leaf.keys[at], p.leaf.heights[at] = key, height
		p.sum += delta
		return delta
	}
	child, before := p.childAt(at)
	delta := p.branch.children[child].set(at-before, key, height)
	for i := child; i < p.n; i++ {
		p.branch.sums[i] += delta
	}
	p.sum += delta
	return delta
}

func (p *heightPage) childAt(at int) (child, before int) {
	counts := &p.branch.counts
	last := p.n - 1
	child = last
	if last > 0 && at < counts[last-1] {
		child = sort.Search(last, func(i int) bool { return counts[i] > at })
	}
	if child != 0 {
		before = counts[child-1]
	}
	return
}

// offsetOf returns the sum before row i, clamped to the sequence bounds.
func (h *heightIndex) offsetOf(i int) float32 {
	if i <= 0 || h.root == nil {
		return 0
	}
	p := h.root
	if i >= p.count {
		return float32(p.sum)
	}
	var offset float64
	for p.branch != nil {
		child, before := p.childAt(i)
		if child > 0 {
			offset += p.branch.sums[child-1]
		}
		i -= before
		p = p.branch.children[child]
	}
	for _, height := range p.leaf.heights[:i] {
		offset += float64(height)
	}
	return float32(offset)
}

// indexAt returns the row containing y. At or past the total height it returns
// len. At a shared boundary it selects the row after that boundary.
func (h *heightIndex) indexAt(y float32) int {
	if h.root == nil {
		return 0
	}
	p := h.root
	if y >= float32(p.sum) {
		return p.count
	}
	var at int
	var offset float64
	for p.branch != nil {
		last := p.n - 1
		child := last
		sums := &p.branch.sums
		if last > 0 && y < float32(offset+sums[last-1]) {
			child = sort.Search(last, func(i int) bool { return y < float32(offset+sums[i]) })
		}
		if child > 0 {
			offset += sums[child-1]
			at += p.branch.counts[child-1]
		}
		p = p.branch.children[child]
	}
	// Search from the closer end of the leaf.
	if y >= float32(offset+p.sum/2) {
		offset += p.sum
		i := p.n - 1
		for ; i >= 0; i-- {
			offset -= float64(p.leaf.heights[i])
			if y >= float32(offset) {
				break
			}
		}
		return at + max(0, i)
	}
	for i, height := range p.leaf.heights[:p.n] {
		offset += float64(height)
		if y < float32(offset) {
			return at + i
		}
	}
	return at + p.n
}

func (h *heightIndex) insert(at int, key any, est float32) {
	if at < 0 || at > h.len() {
		panic("ui: height index insertion out of range")
	}
	if h.root == nil {
		h.root = &heightPage{leaf: new(heightLeaf)}
	}
	if right := h.root.insert(at, key, est); right != nil {
		branch := &heightBranch{}
		branch.children[0], branch.children[1] = h.root, right
		h.root = &heightPage{branch: branch, n: 2}
		h.root.refresh()
	}
}

func (p *heightPage) insert(at int, key any, est float32) *heightPage {
	if p.leaf != nil {
		keys, heights := &p.leaf.keys, &p.leaf.heights
		copy(keys[at+1:p.n+1], keys[at:p.n])
		copy(heights[at+1:p.n+1], heights[at:p.n])
		keys[at], heights[at] = key, est
		p.count++
		p.sum += float64(est)
		p.n++
	} else {
		child, before := p.childAt(at)
		children := &p.branch.children
		if right := children[child].insert(at-before, key, est); right != nil {
			copy(children[child+2:p.n+1], children[child+1:p.n])
			children[child+1] = right
			p.n++
		}
		p.refresh()
	}
	if p.n > p.capacity() {
		return p.split()
	}
	return nil
}

func (p *heightPage) capacity() int {
	if p.leaf != nil {
		return heightLeafSize
	}
	return heightBranchSize
}

func (p *heightPage) split() *heightPage {
	right := &heightPage{n: p.n - p.n/2}
	p.n /= 2
	if p.leaf != nil {
		right.leaf = new(heightLeaf)
		copy(right.leaf.keys[:], p.leaf.keys[p.n:p.n+right.n])
		copy(right.leaf.heights[:], p.leaf.heights[p.n:p.n+right.n])
		clear(p.leaf.keys[p.n : p.n+right.n])
	} else {
		right.branch = new(heightBranch)
		copy(right.branch.children[:], p.branch.children[p.n:p.n+right.n])
		clear(p.branch.children[p.n : p.n+right.n])
	}
	p.refresh()
	right.refresh()
	return right
}

func (h *heightIndex) remove(at int) {
	if at < 0 || at >= h.len() {
		panic("ui: height index removal out of range")
	}
	h.root.remove(at)
	if h.root.branch != nil && h.root.n == 1 {
		h.root = h.root.branch.children[0]
	}
	if h.root.n == 0 {
		h.root = nil
	}
}

func (p *heightPage) remove(at int) {
	if p.leaf != nil {
		keys, heights := &p.leaf.keys, &p.leaf.heights
		p.sum -= float64(heights[at])
		p.count--
		p.n--
		copy(keys[at:p.n], keys[at+1:p.n+1])
		copy(heights[at:p.n], heights[at+1:p.n+1])
		keys[p.n] = nil
		return
	}
	child, before := p.childAt(at)
	children := &p.branch.children
	page := children[child]
	page.remove(at - before)
	if page.n < page.capacity()/2 {
		left := max(0, child-1)
		right := left + 1
		if children[left].rebalance(children[right]) {
			p.n--
			copy(children[right:p.n], children[right+1:p.n+1])
			children[p.n] = nil
		}
	}
	p.refresh()
}

// rebalance merges a pair that fits in one page. Otherwise it transfers
// one entry from the larger page to the page that just underflowed.
func (p *heightPage) rebalance(right *heightPage) bool {
	if p.n+right.n <= p.capacity() {
		if p.leaf != nil {
			copy(p.leaf.keys[p.n:], right.leaf.keys[:right.n])
			copy(p.leaf.heights[p.n:], right.leaf.heights[:right.n])
		} else {
			copy(p.branch.children[p.n:], right.branch.children[:right.n])
		}
		p.n += right.n
		p.refresh()
		return true
	}
	if p.n > right.n {
		// Move the last entry of p to the front of right.
		p.n--
		if p.leaf != nil {
			copy(right.leaf.keys[1:], right.leaf.keys[:right.n])
			copy(right.leaf.heights[1:], right.leaf.heights[:right.n])
			right.leaf.keys[0], right.leaf.heights[0] = p.leaf.keys[p.n], p.leaf.heights[p.n]
			p.leaf.keys[p.n] = nil
		} else {
			copy(right.branch.children[1:], right.branch.children[:right.n])
			right.branch.children[0] = p.branch.children[p.n]
			p.branch.children[p.n] = nil
		}
		right.n++
	} else {
		// Move the first entry of right to the end of p.
		right.n--
		if p.leaf != nil {
			p.leaf.keys[p.n], p.leaf.heights[p.n] = right.leaf.keys[0], right.leaf.heights[0]
			copy(right.leaf.keys[:right.n], right.leaf.keys[1:right.n+1])
			copy(right.leaf.heights[:right.n], right.leaf.heights[1:right.n+1])
			right.leaf.keys[right.n] = nil
		} else {
			p.branch.children[p.n] = right.branch.children[0]
			copy(right.branch.children[:right.n], right.branch.children[1:right.n+1])
			right.branch.children[right.n] = nil
		}
		p.n++
	}
	p.refresh()
	right.refresh()
	return false
}

func (p *heightPage) refresh() {
	p.count, p.sum = 0, 0
	if p.leaf != nil {
		p.count = p.n
		for _, height := range p.leaf.heights[:p.n] {
			p.sum += float64(height)
		}
		return
	}
	for i, child := range p.branch.children[:p.n] {
		p.count += child.count
		p.sum += child.sum
		p.branch.counts[i], p.branch.sums[i] = p.count, p.sum
	}
}

// reset builds a new snapshot in linear time.
func (h *heightIndex) reset(n int, height func(int) float32) {
	h.root = nil
	if n == 0 {
		return
	}
	capacity := heightLeafSize
	for capacity < n {
		capacity *= heightBranchSize
	}
	h.root = buildHeightPage(0, n, capacity, true, height)
}

func buildHeightPage(first, n, capacity int, root bool, height func(int) float32) *heightPage {
	if capacity == heightLeafSize {
		page := &heightPage{leaf: new(heightLeaf), n: n}
		for i := range n {
			page.leaf.heights[i] = height(first + i)
		}
		page.refresh()
		return page
	}
	childCapacity := capacity / heightBranchSize
	children := (n + childCapacity - 1) / childCapacity
	if !root {
		children = max(children, heightBranchSize/2)
	}
	page := &heightPage{branch: new(heightBranch), n: children}
	for i := range children {
		start, end := n*i/children, n*(i+1)/children
		page.branch.children[i] = buildHeightPage(first+start, end-start, childCapacity, false, height)
	}
	page.refresh()
	return page
}

func (h *heightIndex) valueAt(i int) float32 {
	p := h.root
	for p.branch != nil {
		at, before := p.childAt(i)
		i -= before
		p = p.branch.children[at]
	}
	return p.leaf.heights[i]
}
