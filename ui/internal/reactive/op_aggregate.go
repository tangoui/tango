package reactive

import (
	"math"
	"math/bits"
)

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
	float     floatSum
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
		s.float = floatSum{}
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

// floatSum accumulates finite float64 operands as a signed integer in units
// of the smallest subnormal. 2176 bits cover even MaxInt64 maximal operands.
type floatSum struct {
	words                         [34]uint64
	nan, positiveInf, negativeInf int
}

func (s *floatSum) add(n float64, remove bool) {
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
		binary := math.Float64bits(n)
		exponent := int(binary>>52) & 0x7ff
		significand := binary & (uint64(1)<<52 - 1)
		if exponent != 0 {
			significand |= uint64(1) << 52
		}
		shift := uint(max(0, exponent-1))
		i, offset := shift/64, shift%64
		lo, hi := significand<<offset, significand>>(64-offset)
		var carry uint64
		if (binary>>63 != 0) != remove {
			s.words[i], carry = bits.Sub64(s.words[i], lo, 0)
			s.words[i+1], carry = bits.Sub64(s.words[i+1], hi, carry)
			for i += 2; carry != 0 && i < uint(len(s.words)); i++ {
				s.words[i], carry = bits.Sub64(s.words[i], 0, carry)
			}
		} else {
			s.words[i], carry = bits.Add64(s.words[i], lo, 0)
			s.words[i+1], carry = bits.Add64(s.words[i+1], hi, carry)
			for i += 2; carry != 0 && i < uint(len(s.words)); i++ {
				s.words[i], carry = bits.Add64(s.words[i], 0, carry)
			}
		}
	}
}

func (s *floatSum) value() float64 {
	switch {
	case s.nan != 0 || s.positiveInf != 0 && s.negativeInf != 0:
		return math.NaN()
	case s.positiveInf != 0:
		return math.Inf(1)
	case s.negativeInf != 0:
		return math.Inf(-1)
	}
	magnitude := &s.words
	var negative [34]uint64
	sign := s.words[len(s.words)-1]>>63 != 0
	if sign {
		var borrow uint64
		for i, w := range s.words {
			negative[i], borrow = bits.Sub64(0, w, borrow)
		}
		magnitude = &negative
	}
	top := len(magnitude) - 1
	for top > 0 && magnitude[top] == 0 {
		top--
	}
	width := top*64 + bits.Len64(magnitude[top])
	shift := uint(max(0, width-53))
	i, offset := shift/64, shift%64
	result := magnitude[i] >> offset
	if offset != 0 {
		result |= magnitude[i+1] << (64 - offset)
	}
	if shift != 0 {
		round := shift - 1
		word, bit := round/64, round%64
		if magnitude[word]&(uint64(1)<<bit) != 0 {
			sticky := magnitude[word]&(uint64(1)<<bit-1) != 0
			for j := uint(0); j < word && !sticky; j++ {
				sticky = magnitude[j] != 0
			}
			if sticky || result&1 != 0 {
				result++
			}
		}
	}
	v := math.Ldexp(float64(result), int(shift)-1074)
	if sign {
		return -v
	}
	return v
}
