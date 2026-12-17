package reactive

// One link per directed cycle is kept outside the link-cut tree. All its
// nodes become display roots. Ordinary ancestry updates use only the
// amortized logarithmic operations on the preferred paths below.
func (s *treeState[K, V]) link(r, p *treeRow[K, V]) {
	r.parent = p
	if p.pathRoot() == r {
		r.closingEdge = p
		s.cycles++
		s.cycleCreated = true
		for n := p; ; n = n.parent {
			n.cyclic = true
			s.relocate(n)
			if n == r {
				break
			}
		}
		return
	}
	r.exposePath()
	r.pathParent = p
	s.relocate(r)
}

func (s *treeState[K, V]) unlink(r *treeRow[K, V]) {
	if r.parent == nil {
		return
	}
	if !r.cyclic {
		r.cutPath()
		r.parent = nil
		s.relocate(r)
		return
	}

	root := r.pathRoot()
	closing := root.closingEdge
	if r != root {
		r.cutPath()
		root.exposePath()
		root.pathParent = closing
	}
	root.closingEdge = nil
	s.cycles--
	for n := closing; ; n = n.parent {
		n.cyclic = false
		if n != r {
			s.relocate(n)
		}
		if n == root {
			break
		}
	}
	r.parent = nil
	s.relocate(r)
}

func (r *treeRow[K, V]) pathRoot() *treeRow[K, V] {
	r.exposePath()
	for r.pathLeft != nil {
		r = r.pathLeft
	}
	r.splayPath()
	return r
}

func (r *treeRow[K, V]) cutPath() {
	r.exposePath()
	r.pathLeft.pathParent = nil
	r.pathLeft = nil
}

func (r *treeRow[K, V]) exposePath() {
	var previous *treeRow[K, V]
	for n := r; n != nil; n = n.pathParent {
		n.splayPath()
		n.pathRight = previous
		if previous != nil {
			previous.pathParent = n
		}
		previous = n
	}
	r.splayPath()
}

func (r *treeRow[K, V]) auxiliaryRoot() bool {
	p := r.pathParent
	return p == nil || (p.pathLeft != r && p.pathRight != r)
}

func (r *treeRow[K, V]) splayPath() {
	for !r.auxiliaryRoot() {
		p := r.pathParent
		if !p.auxiliaryRoot() {
			g := p.pathParent
			if (g.pathLeft == p) == (p.pathLeft == r) {
				p.rotatePath()
			} else {
				r.rotatePath()
			}
		}
		r.rotatePath()
	}
}

func (r *treeRow[K, V]) rotatePath() {
	p := r.pathParent
	g := p.pathParent
	if !p.auxiliaryRoot() {
		if g.pathLeft == p {
			g.pathLeft = r
		} else {
			g.pathRight = r
		}
	}
	r.pathParent = g
	p.pathParent = r
	if p.pathLeft == r {
		p.pathLeft, r.pathRight = r.pathRight, p
		if p.pathLeft != nil {
			p.pathLeft.pathParent = p
		}
	} else {
		p.pathRight, r.pathLeft = r.pathLeft, p
		if p.pathRight != nil {
			p.pathRight.pathParent = p
		}
	}
}
