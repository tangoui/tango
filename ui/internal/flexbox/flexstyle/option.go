package flexstyle

import "github.com/tangoui/tango/ui/geom"

// Option is a single layout change and its operands. A zero value is a no-op.
type Option struct {
	_      [0]func() // keep layout.Option non-comparable
	kind   optionKind
	values [4]float32
}

type optionKind uint8

const (
	_ optionKind = iota
	OptGap
	OptPad
	OptMargin
	OptGrow
	OptShrink
	OptBasis
	OptW
	OptH
	OptSize
	OptMinW
	OptMaxW
	OptMinH
	OptMaxH
	OptAlignItems
	OptSelf
	OptJustifyContent
	OptCenter
	OptWrapItems
	OptFill
	OptAbs
	OptDir
	OptPhysical
	OptScrollX
	OptScrollY
	OptNoStretch
	OptStretch
)

func MakeOption(kind optionKind, values ...float32) Option {
	opt := Option{kind: kind}
	copy(opt.values[:], values)
	return opt
}

func Apply[D, A, J ~uint8](s *Style[D, A, J], opt Option) {
	x, y, z, w := opt.values[0], opt.values[1], opt.values[2], opt.values[3]
	switch opt.kind {
	case OptGap:
		s.Gap, s.LineGap = x, y
	case OptPad:
		s.Padding = geom.Insets{Left: x, Top: y, Right: z, Bottom: w}
	case OptMargin:
		s.Margin = geom.Insets{Left: x, Top: y, Right: z, Bottom: w}
	case OptGrow:
		s.Grow = x
	case OptShrink:
		s.Shrink = x
	case OptBasis:
		s.Basis, s.HasBasis = x, true
	case OptW:
		s.Width = x
	case OptH:
		s.Height = x
	case OptSize:
		s.Width, s.Height = x, y
	case OptMinW:
		s.MinW = x
	case OptMaxW:
		s.MaxW = x
	case OptMinH:
		s.MinH = x
	case OptMaxH:
		s.MaxH = x
	case OptAlignItems:
		s.Align = A(x)
	case OptSelf:
		s.AlignSelf = A(x)
	case OptJustifyContent:
		s.Justify = J(x)
	case OptCenter:
		s.Align, s.Justify = A(x), J(y)
	case OptWrapItems:
		s.Wrap = true
	case OptFill:
		s.Grow, s.AlignSelf = 1, A(x)
	case OptAbs:
		s.Absolute, s.Pos = true, Pos{Left: x, Top: y, Right: z, Bottom: w}
	case OptDir:
		s.Dir = D(x)
	case OptPhysical:
		s.NoMirror = true
	case OptScrollX:
		s.ScrollX = true
	case OptScrollY:
		s.ScrollY = true
	case OptNoStretch:
		s.NoStretch = true
	case OptStretch:
		s.NoStretch, s.AlignSelf = false, A(x)
	}
}
