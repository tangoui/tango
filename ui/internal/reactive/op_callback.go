package reactive

// keyDependencies keeps the callback dependencies of the rows that still use
// them. A callback that reads no reactive state needs no per-row node.
type keyDependencies[K comparable] map[K]*node

type callbackCapture struct {
	owner *node
	row   *node
}

func (c *callbackCapture) track(g *Graph, source *node) {
	if c.row == nil {
		c.row = &node{onDirty: c.owner.onDirty}
	}
	g.linkSource(c.row, source)
}

func evaluateForKey[K comparable, V any](g *Graph, deps *keyDependencies[K], key K, fn func() V) V {
	owner := g.stack[len(g.stack)-1]
	prior := g.callbackCapture
	row := (*deps)[key]
	if row != nil {
		row.cursor = 0
	}
	g.callbackCapture = callbackCapture{owner: owner, row: row}
	defer func() {
		row := g.callbackCapture.row
		g.callbackCapture = prior
		if row != nil {
			row.truncateSources(row.cursor)
			if len(row.sources) == 0 {
				delete(*deps, key)
			} else {
				if *deps == nil {
					*deps = make(keyDependencies[K])
				}
				(*deps)[key] = row
			}
		}
	}()
	return fn()
}

func (d *keyDependencies[K]) forget(g *Graph, key K) {
	if row := (*d)[key]; row != nil {
		g.dispose(row)
		delete(*d, key)
	}
}

func (d *keyDependencies[K]) clear(g *Graph) {
	for _, row := range *d {
		g.dispose(row)
	}
	*d = nil
}
