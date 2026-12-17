package reactive

import "math"

func Count[K comparable, V any](src ViewInput[K, V]) *Computed[int] {
	return &Computed[int]{equal: equalNumber[int], setup: func(*Graph) (func(*Graph) int, func()) {
		return func(g *Graph) int { return ReadLen(g, src) }, nil
	}}
}

type sumNumber interface{ int | int64 | float64 }

func equalNumber[N sumNumber](a, b N) bool { return a == b }

func Sum[K comparable, V any, N sumNumber](src ViewInput[K, V], fn func(K, V) N) *Computed[N] {
	var zero N
	_, floating := any(zero).(float64)
	return &Computed[N]{equal: equalNumber[N], setup: func(*Graph) (func(*Graph) N, func()) {
		s := sumState[K, V, N]{src: src, fn: fn, floating: floating}
		return s.read, s.close
	}}
}

type sumState[K comparable, V any, N sumNumber] struct {
	src       ViewInput[K, V]
	fn        func(K, V) N
	cursor    *Cursor[K]
	values    map[K]N
	total     N
	float     compensatedSum
	floating  bool
	sinceScan int
	rebuild   bool
}

func (s *sumState[K, V, N]) read(g *Graph) N {
	input := s.src.resolve(g)
	if s.cursor == nil {
		s.cursor = input.cursor()
		s.rebuild = true
	}
	edits, reset := s.cursor.Next()
	rebuild := s.rebuild || reset || s.floating && s.sinceScan+len(edits) >= 4096
	for _, edit := range edits {
		if edit.Kind == Reset {
			rebuild = true
			break
		}
	}
	// A recovered callback panic rebuilds from the current view.
	s.rebuild = true
	view := input.view()
	if rebuild {
		s.values = make(map[K]N, view.Len())
		s.total = 0
		s.float = compensatedSum{}
		s.sinceScan = 0
		view.Range(0, view.Len(), func(_ int, k K, v V) bool {
			n := s.fn(k, v)
			s.values[k] = n
			s.add(n, false)
			return true
		})
	} else {
		s.sinceScan += len(edits)
		if len(edits) == 1 {
			if edits[0].Kind != Moved {
				s.change(view, edits[0].Key)
			}
		} else if len(edits) > 1 {
			keys := make(map[K]struct{}, len(edits))
			for _, edit := range edits {
				if edit.Kind == Moved {
					continue
				}
				if _, seen := keys[edit.Key]; !seen {
					keys[edit.Key] = struct{}{}
					s.change(view, edit.Key)
				}
			}
		}
	}
	s.rebuild = false
	if s.floating {
		return N(s.float.value())
	}
	return s.total
}

func (s *sumState[K, V, N]) change(view viewReader[K, V], k K) {
	if n, ok := s.values[k]; ok {
		s.add(n, true)
	}
	if v, ok := view.Get(k); ok {
		n := s.fn(k, v)
		s.add(n, false)
		s.values[k] = n
	} else {
		delete(s.values, k)
	}
}

func (s *sumState[K, V, N]) add(n N, remove bool) {
	if s.floating {
		s.float.add(float64(n), remove)
	} else if remove {
		s.total -= n
	} else {
		s.total += n
	}
}

func (s *sumState[K, V, N]) close() {
	if s.cursor != nil {
		s.cursor.Close()
	}
}

type compensatedSum struct {
	total, correction             float64
	nan, positiveInf, negativeInf int
}

func (s *compensatedSum) add(n float64, remove bool) {
	delta := 1
	if remove {
		delta = -1
	}
	switch {
	case math.IsNaN(n):
		s.nan += delta
	case math.IsInf(n, 1):
		s.positiveInf += delta
	case math.IsInf(n, -1):
		s.negativeInf += delta
	default:
		if remove {
			n = -n
		}
		next := s.total + n
		if math.Abs(s.total) >= math.Abs(n) {
			s.correction += (s.total - next) + n
		} else {
			s.correction += (n - next) + s.total
		}
		s.total = next
	}
}

func (s *compensatedSum) value() float64 {
	switch {
	case s.nan != 0 || s.positiveInf != 0 && s.negativeInf != 0:
		return math.NaN()
	case s.positiveInf != 0:
		return math.Inf(1)
	case s.negativeInf != 0:
		return math.Inf(-1)
	default:
		return s.total + s.correction
	}
}
