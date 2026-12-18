package reactive

// splice inserts a balanced batch into the existing sequence in O(k + log n).
func (s *opStore[K, V]) splice(at int, rows []opEntry[K, V]) {
	switch len(rows) {
	case 0:
		return
	case 1:
		s.insert(at, rows[0].key, rows[0].val)
		return
	}
	t := &s.tree
	if s.index == nil {
		s.index = make(map[K]int32, len(rows))
	}
	if t.nodes == nil {
		t.nodes = make([]orderRow[opEntry[K, V]], 1)
		t.heights = make([]uint8, 1)
		if t.measure != nil {
			t.weights = make([]weightPair, 1)
		}
	}
	var makeTree func(int, int, int32) int32
	makeTree = func(from, to int, parent int32) int32 {
		if from == to {
			return 0
		}
		mid := from + (to-from)/2
		row := rows[mid]
		id := t.free
		if id == 0 {
			id = int32(len(t.nodes))
			t.nodes = append(t.nodes, orderRow[opEntry[K, V]]{})
			t.heights = append(t.heights, 0)
			if t.measure != nil {
				t.weights = append(t.weights, weightPair{})
			}
		} else {
			t.free = t.nodes[id].left
		}
		s.index[row.key] = id
		left, right := makeTree(from, mid, id), makeTree(mid+1, to, id)
		t.nodes[id] = orderRow[opEntry[K, V]]{item: row, parent: parent, left: left, right: right}
		t.recount(id)
		return id
	}
	batch := makeTree(0, len(rows), 0)
	left, right := t.split(t.root, at)
	t.root = t.concatenate(t.concatenate(left, batch), right)
	t.nodes[t.root].parent = 0
	for i, row := range rows {
		s.record(Change[K]{Kind: Inserted, Key: row.key, From: -1, To: at + i})
	}
}

func (s *opStore[K, V]) removeRange(from, to int) {
	switch to - from {
	case 0:
		return
	case 1:
		s.remove(s.KeyAt(from))
		return
	}
	t := &s.tree
	left, rest := t.split(t.root, from)
	removed, right := t.split(rest, to-from)
	t.root = t.concatenate(left, right)
	if t.root != 0 {
		t.nodes[t.root].parent = 0
	}
	var recycle func(int32)
	recycle = func(id int32) {
		if id == 0 {
			return
		}
		n := t.nodes[id]
		recycle(n.left)
		delete(s.index, n.item.key)
		s.record(Change[K]{Kind: Removed, Key: n.item.key, From: from, To: -1})
		t.nodes[id] = orderRow[opEntry[K, V]]{left: t.free}
		t.free = id
		recycle(n.right)
	}
	recycle(removed)
}

func (t *orderTree[T]) split(root int32, at int) (int32, int32) {
	if root == 0 || at == 0 {
		return 0, root
	}
	if at == t.size(root) {
		return root, 0
	}
	n := &t.nodes[root]
	count := t.size(n.left)
	if at <= count {
		left, right := t.split(n.left, at)
		return left, t.join(right, root, n.right)
	}
	left, right := t.split(n.right, at-count-1)
	return t.join(n.left, root, left), right
}

func (t *orderTree[T]) concatenate(left, right int32) int32 {
	if left == 0 {
		return right
	}
	if right == 0 {
		return left
	}
	rest, first := t.deleteUnder(right, 0)
	return t.join(left, first, rest)
}

// join combines two AVL trees with one row between them.
func (t *orderTree[T]) join(left, id, right int32) int32 {
	switch lh, rh := t.height(left), t.height(right); {
	case lh > rh+1:
		n := &t.nodes[left]
		n.right = t.join(n.right, id, right)
		t.nodes[n.right].parent = left
		return t.balance(left)
	case rh > lh+1:
		n := &t.nodes[right]
		n.left = t.join(left, id, n.left)
		t.nodes[n.left].parent = right
		return t.balance(right)
	default:
		t.nodes[id].left, t.nodes[id].right = left, right
		if left != 0 {
			t.nodes[left].parent = id
		}
		if right != 0 {
			t.nodes[right].parent = id
		}
		t.recount(id)
		return id
	}
}

// moveRange rotates the earlier of two consecutive intervals past the later
// one by splitting and joining the sequence. Only cursor consumers need
// individual edits, and moving the shorter interval gives the same order.
func (s *opStore[K, V]) moveRange(from, end, at int, hasReaders bool) {
	start, middle, stop := from, end, at
	if at < from {
		start, middle, stop = at, from, end
	}
	if !hasReaders {
		s.record(Change[K]{Kind: Moved, From: start, To: stop - 1})
	} else if middle-start <= stop-middle {
		s.Range(start, middle, func(_ int, k K, _ V) bool {
			s.record(Change[K]{Kind: Moved, Key: k, From: start, To: stop - 1})
			return true
		})
	} else {
		s.Range(middle, stop, func(i int, k K, _ V) bool {
			s.record(Change[K]{Kind: Moved, Key: k, From: i, To: start + i - middle})
			return true
		})
	}
	t := &s.tree
	head, rest := t.split(t.root, start)
	left, rest := t.split(rest, middle-start)
	right, tail := t.split(rest, stop-middle)
	t.root = t.concatenate(t.concatenate(head, right), t.concatenate(left, tail))
	t.nodes[t.root].parent = 0
}
