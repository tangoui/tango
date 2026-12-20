package reactive

func newMap[K comparable, V, W any](src ViewInput[K, V], fn func(*Graph, K, V) W) ViewInput[K, W] {
	if _, direct := src.(*CollectionSource[K, V]); direct {
		return newMapWithOrder(src, fn, func(in viewReader[K, V]) (collectionMapOrder[K, V], bool) {
			return collectionMapOrder[K, V]{*in.(*Snapshot[K, V])}, true
		})
	}
	return newMapWithOrder(src, fn, pinnedMapOrder[K, V])
}

func newMapWithOrder[K comparable, V, W any, O mapOrder[K]](src ViewInput[K, V], fn func(*Graph, K, V) W, pinOrder func(viewReader[K, V]) (O, bool)) ViewInput[K, W] {
	return newOperator(src, func() transformer[K, V, K, W] {
		var deps keyDependencies[K]
		var projection mapProjection[K, W, O]
		mapped := func(g *Graph, k K, v V) W {
			return evaluateForKey(g, &deps, k, func() W { return fn(g, k, v) })
		}
		return transformer[K, V, K, W]{
			clearKeys: deps.clear,
			build: func(g *Graph, in viewReader[K, V], out *opStore[K, W]) {
				if order, ok := pinOrder(in); ok {
					projection.order = order
					projection.values = make(map[K]W, in.Len())
					in.Range(0, in.Len(), func(_ int, k K, v V) bool {
						projection.values[k] = mapped(g, k, v)
						return true
					})
					out.projection = &projection
					return
				}
				projection = mapProjection[K, W, O]{}
				out.projection = nil
				rows := make([]opEntry[K, W], in.Len())
				in.Range(0, in.Len(), func(i int, k K, v V) bool {
					rows[i] = opEntry[K, W]{k, mapped(g, k, v)}
					return true
				})
				out.load(rows)
			},
			apply: func(g *Graph, in viewReader[K, V], out *opStore[K, W], edits []Change[K]) {
				value := cacheEditValues(len(edits), func(k K, v V) W { return mapped(g, k, v) })
				projected := out.projection != nil
				for _, edit := range edits {
					k := edit.Key
					switch edit.Kind {
					case Inserted, Updated:
						var result W
						if v, ok := in.Get(k); ok {
							result = value(k, v)
						} else if edit.Kind == Updated {
							continue
						}
						if projected {
							projection.values[k] = result
						} else if edit.Kind == Inserted {
							out.insert(edit.To, k, result)
						} else {
							out.update(k, result)
						}
					case Removed:
						if _, ok := in.Get(k); !ok {
							deps.forget(g, k)
						}
						if projected {
							delete(projection.values, k)
						} else {
							out.remove(k)
						}
					case Moved:
						if !projected {
							out.move(k, edit.To)
						}
					}
					if projected {
						out.record(edit)
					}
				}
				if projected {
					projection.order, _ = pinOrder(in)
				}
			},
		}
	})
}

// An edit stream can reference one key repeatedly. Its callback only needs the
// value from the final pinned snapshot, so compute it once for the batch.
func cacheEditValues[K comparable, V, W any](edits int, fn func(K, V) W) func(K, V) W {
	if edits == 1 {
		return fn
	}
	cache := make(map[K]W)
	return func(k K, v V) W {
		if value, ok := cache[k]; ok {
			return value
		}
		value := fn(k, v)
		cache[k] = value
		return value
	}
}

// A collection snapshot is pinned by value. A Map projection exposes the
// same immutable order without exposing its mutable cache to downstream maps.
type mapOrder[K comparable] interface {
	viewOrder[K]
	rangeKeys(int, int, func(int, K) bool)
}

type collectionMapOrder[K comparable, V any] struct{ Snapshot[K, V] }

func (s collectionMapOrder[K, V]) rangeKeys(from, to int, fn func(int, K) bool) {
	s.Range(from, to, func(i int, k K, _ V) bool { return fn(i, k) })
}

func pinnedMapOrder[K comparable, V any](in viewReader[K, V]) (mapOrder[K], bool) {
	if projected, ok := in.(interface{ pinMapOrder() mapOrder[K] }); ok {
		return projected.pinMapOrder(), true
	}
	return nil, false
}

type mapProjection[K comparable, V any, O mapOrder[K]] struct {
	order  O
	values map[K]V
}

func (v *mapProjection[K, V, O]) pinMapOrder() mapOrder[K] { return v.order }

func (v *mapProjection[K, V, O]) Len() int        { return v.order.Len() }
func (v *mapProjection[K, V, O]) KeyAt(at int) K  { return v.order.KeyAt(at) }
func (v *mapProjection[K, V, O]) IndexOf(k K) int { return v.order.IndexOf(k) }
func (v *mapProjection[K, V, O]) At(at int) (K, V) {
	k := v.KeyAt(at)
	return k, v.values[k]
}
func (v *mapProjection[K, V, O]) Get(k K) (V, bool) {
	val, ok := v.values[k]
	return val, ok
}
func (v *mapProjection[K, V, O]) Range(from, to int, fn func(int, K, V) bool) {
	v.order.rangeKeys(from, to, func(i int, k K) bool {
		return fn(i, k, v.values[k])
	})
}
