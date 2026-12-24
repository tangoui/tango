package layout

import (
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/internal/flexbox/flexstyle"
)

// Gap sets the main-axis gap between children (and the wrap line gap).
func Gap(v float32) Option {
	return Option(flexstyle.MakeOption(flexstyle.OptGap, v, v))
}

// GapXY sets main-axis gap and wrapped-line gap separately.
func GapXY(main, lines float32) Option {
	return Option(flexstyle.MakeOption(flexstyle.OptGap, main, lines))
}

// Pad sets equal padding.
func Pad(v float32) Option {
	return Option(flexstyle.MakeOption(flexstyle.OptPad, v, v, v, v))
}

// PadVH sets CSS two-value padding.
func PadVH(v, h float32) Option {
	return Option(flexstyle.MakeOption(flexstyle.OptPad, h, v, h, v))
}

// Padding sets per-edge padding.
func Padding(in geom.Insets) Option {
	return Option(flexstyle.MakeOption(flexstyle.OptPad, in.Left, in.Top, in.Right, in.Bottom))
}

// Margin sets per-edge margin.
func Margin(in geom.Insets) Option {
	return Option(flexstyle.MakeOption(flexstyle.OptMargin, in.Left, in.Top, in.Right, in.Bottom))
}

// Grow sets the flex grow factor (basis defaults to 0).
func Grow(g float32) Option {
	return Option(flexstyle.MakeOption(flexstyle.OptGrow, g))
}

// Shrink sets the flex shrink factor.
func Shrink(v float32) Option {
	return Option(flexstyle.MakeOption(flexstyle.OptShrink, v))
}

// Basis sets an explicit flex basis.
func Basis(v float32) Option {
	return Option(flexstyle.MakeOption(flexstyle.OptBasis, v))
}

// W fixes the width.
func W(v float32) Option {
	return Option(flexstyle.MakeOption(flexstyle.OptW, v))
}

// H fixes the height.
func H(v float32) Option {
	return Option(flexstyle.MakeOption(flexstyle.OptH, v))
}

// Size fixes both dimensions.
func Size(w, h float32) Option {
	return Option(flexstyle.MakeOption(flexstyle.OptSize, w, h))
}

// MinW / MaxW / MinH / MaxH clamp the size.
func MinW(v float32) Option {
	return Option(flexstyle.MakeOption(flexstyle.OptMinW, v))
}
func MaxW(v float32) Option {
	return Option(flexstyle.MakeOption(flexstyle.OptMaxW, v))
}
func MinH(v float32) Option {
	return Option(flexstyle.MakeOption(flexstyle.OptMinH, v))
}
func MaxH(v float32) Option {
	return Option(flexstyle.MakeOption(flexstyle.OptMaxH, v))
}

// Align sets cross-axis alignment of children.
func AlignItems(a Align) Option {
	return Option(flexstyle.MakeOption(flexstyle.OptAlignItems, float32(a)))
}

// Self sets this node's own cross-axis alignment.
func Self(a Align) Option {
	return Option(flexstyle.MakeOption(flexstyle.OptSelf, float32(a)))
}

// JustifyContent sets main-axis distribution.
func JustifyContent(j Justify) Option {
	return Option(flexstyle.MakeOption(flexstyle.OptJustifyContent, float32(j)))
}

// Center centers children on both axes.
func Center() Option {
	return Option(flexstyle.MakeOption(flexstyle.OptCenter, float32(AlignCenter), float32(JustifyCenter)))
}

// Middle centers children on the cross axis (vertical centering in rows).
func Middle() Option {
	return Option(flexstyle.MakeOption(flexstyle.OptAlignItems, float32(AlignCenter)))
}

// Between spreads children with space-between.
func Between() Option {
	return Option(flexstyle.MakeOption(flexstyle.OptJustifyContent, float32(JustifySpaceBetween)))
}

// End packs children at the end of the main axis.
func End() Option {
	return Option(flexstyle.MakeOption(flexstyle.OptJustifyContent, float32(JustifyEnd)))
}

// WrapItems enables wrapping.
func WrapItems() Option {
	return Option(flexstyle.MakeOption(flexstyle.OptWrapItems))
}

// Fill makes the node grow on the main axis and stretch on the cross axis.
func Fill() Option {
	return Option(flexstyle.MakeOption(flexstyle.OptFill, float32(AlignStretch)))
}

// Abs positions the node absolutely; pass Unset for unused edges.
func Abs(left, top, right, bottom float32) Option {
	return Option(flexstyle.MakeOption(flexstyle.OptAbs, left, top, right, bottom))
}

// Dir sets the container direction.
func Dir(d Direction) Option {
	return Option(flexstyle.MakeOption(flexstyle.OptDir, float32(d)))
}

// Physical keeps the node at its physical (LTR) position inside an RTL
// parent: its x is not mirrored. Use it for things pinned to a physical
// edge regardless of reading direction. It does not affect the node's own
// children; those follow the node's RTL flag.
func Physical() Option {
	return Option(flexstyle.MakeOption(flexstyle.OptPhysical))
}

// PadSE sets vertical padding v and inline start/end padding. Left/Right of
// geom.Insets are the start/end sides (they swap physically in RTL boxes).
func PadSE(v, start, end float32) Option {
	return Option(flexstyle.MakeOption(flexstyle.OptPad, start, v, end, v))
}

// ScrollX lets the content exceed the box horizontally; the container
// scrolls or clips it.
func ScrollX() Option {
	return Option(flexstyle.MakeOption(flexstyle.OptScrollX))
}

// ScrollY lets the content exceed the box vertically.
func ScrollY() Option {
	return Option(flexstyle.MakeOption(flexstyle.OptScrollY))
}

// NoStretch keeps the node's own cross size where the alignment would
// stretch it; it is then placed at the start of the cross axis.
func NoStretch() Option {
	return Option(flexstyle.MakeOption(flexstyle.OptNoStretch))
}

// Stretch makes the node fill the cross axis, undoing NoStretch.
func Stretch() Option {
	return Option(flexstyle.MakeOption(flexstyle.OptStretch, float32(AlignStretch)))
}
