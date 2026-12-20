package reactive

// One link per directed cycle is kept outside the link-cut tree. All its
// nodes become display roots. Ordinary ancestry updates use only the
// amortized logarithmic operations on the preferred paths below.
func (s *treeState[K, V]) link(id, parent int32) {
	r := s.treeRow(id)
	r.parent = parent
	if s.pathRoot(parent) == id {
		r.closingEdge = parent
		s.cycles++
		s.cycleCreated = true
		for n := parent; ; n = s.treeRow(n).parent {
			row := s.treeRow(n)
			row.cyclic = true
			s.relocate(row)
			if n == id {
				break
			}
		}
		return
	}
	s.exposePath(id)
	r.pathParent = parent
	s.relocate(r)
}

func (s *treeState[K, V]) unlink(id int32) {
	r := s.treeRow(id)
	if r.parent == 0 {
		return
	}
	if !r.cyclic {
		s.cutPath(id)
		r.parent = 0
		s.relocate(r)
		return
	}

	root := s.pathRoot(id)
	closing := s.treeRow(root).closingEdge
	if id != root {
		s.cutPath(id)
		s.exposePath(root)
		s.treeRow(root).pathParent = closing
	}
	s.treeRow(root).closingEdge = 0
	s.cycles--
	for n := closing; ; n = s.treeRow(n).parent {
		row := s.treeRow(n)
		row.cyclic = false
		if n != id {
			s.relocate(row)
		}
		if n == root {
			break
		}
	}
	r.parent = 0
	s.relocate(r)
}

func (s *treeState[K, V]) pathRoot(id int32) int32 {
	s.exposePath(id)
	for s.treeRow(id).pathLeft != 0 {
		id = s.treeRow(id).pathLeft
	}
	s.splayPath(id)
	return id
}

func (s *treeState[K, V]) cutPath(id int32) {
	s.exposePath(id)
	r := s.treeRow(id)
	s.treeRow(r.pathLeft).pathParent = 0
	r.pathLeft = 0
}

func (s *treeState[K, V]) exposePath(id int32) {
	var previous int32
	for n := id; n != 0; n = s.treeRow(n).pathParent {
		s.splayPath(n)
		s.treeRow(n).pathRight = previous
		if previous != 0 {
			s.treeRow(previous).pathParent = n
		}
		previous = n
	}
	s.splayPath(id)
}

func (s *treeState[K, V]) auxiliaryRoot(id int32) bool {
	parent := s.treeRow(id).pathParent
	if parent == 0 {
		return true
	}
	p := s.treeRow(parent)
	return p.pathLeft != id && p.pathRight != id
}

func (s *treeState[K, V]) splayPath(id int32) {
	for !s.auxiliaryRoot(id) {
		parent := s.treeRow(id).pathParent
		p := s.treeRow(parent)
		if !s.auxiliaryRoot(parent) {
			g := s.treeRow(p.pathParent)
			if (g.pathLeft == parent) == (p.pathLeft == id) {
				s.rotatePath(parent)
			} else {
				s.rotatePath(id)
			}
		}
		s.rotatePath(id)
	}
}

func (s *treeState[K, V]) rotatePath(id int32) {
	r := s.treeRow(id)
	parent := r.pathParent
	p := s.treeRow(parent)
	grandparent := p.pathParent
	if !s.auxiliaryRoot(parent) {
		g := s.treeRow(grandparent)
		if g.pathLeft == parent {
			g.pathLeft = id
		} else {
			g.pathRight = id
		}
	}
	r.pathParent = grandparent
	p.pathParent = id
	if p.pathLeft == id {
		p.pathLeft, r.pathRight = r.pathRight, parent
		if p.pathLeft != 0 {
			s.treeRow(p.pathLeft).pathParent = parent
		}
	} else {
		p.pathRight, r.pathLeft = r.pathLeft, parent
		if p.pathRight != 0 {
			s.treeRow(p.pathRight).pathParent = parent
		}
	}
}
