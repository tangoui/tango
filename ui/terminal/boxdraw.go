package terminal

import (
	"math"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/theme"
)

func isGridGlyph(r rune) bool {
	return r >= 0x2500 && r <= 0x259f || r >= 0xe0b0 && r <= 0xe0b3
}

func drawGridGlyph(l *paint.List, c geom.Rect, ch rune, fg theme.Color) {
	switch {
	case ch >= 0x2580 && ch <= 0x259f:
		drawBlock(l, c, ch, fg)
	case ch >= 0xe0b0:
		a, b := c.X, c.Right()
		if ch >= 0xe0b2 {
			a, b = b, a
		}
		path := paint.NewPath().MoveTo(a, c.Y).LineTo(b, c.Y+c.H/2).LineTo(a, c.Bottom())
		if ch%2 == 0 {
			l.Path(path.Close(), fg)
		} else {
			l.Path(paint.StrokeToFill(path, paint.StrokeStyle{Width: 1}), fg)
		}
	case ch >= 0x2571 && ch <= 0x2573:
		for _, rising := range []bool{false, true} {
			if ch != 0x2573 && rising != (ch == 0x2571) {
				continue
			}
			top, bottom := c.Y, c.Bottom()
			if rising {
				top, bottom = bottom, top
			}
			path := paint.NewPath().MoveTo(c.X, top).LineTo(c.Right(), bottom)
			l.Path(paint.StrokeToFill(path, paint.StrokeStyle{Width: 1}), fg)
		}
	default:
		drawBox(l, c, ch, fg)
	}
}

func drawBox(l *paint.List, c geom.Rect, ch rune, fg theme.Color) {
	arms := boxArms[ch-0x2500]
	x := float32(math.Floor(float64(c.X + c.W/2)))
	y := float32(math.Floor(float64(c.Y + c.H/2)))
	if (ch <= 0x250b && ch >= 0x2504) || (ch >= 0x254c && ch <= 0x254f) {
		drawDashedBox(l, c, x, y, ch, fg)
		return
	}
	if arms == [4]uint8{1, 1, 0, 0} {
		l.Fill(geom.Rect{X: c.X, Y: y, W: c.W, H: 1}, geom.Radii{}, fg)
		return
	}
	for dir, weight := range arms {
		if weight == 0 {
			continue
		}
		offset, width, count := float32(0), float32(1), 1
		switch weight {
		case 2:
			offset, width = -1, 3
		case 3:
			offset, count = -1, 2
		}
		for i := range count {
			d := offset + float32(i)*2
			var r geom.Rect
			switch dir {
			case 0:
				r = geom.Rect{X: c.X, Y: y + d, W: x + 1 - c.X, H: width}
			case 1:
				r = geom.Rect{X: x, Y: y + d, W: c.Right() - x, H: width}
			case 2:
				r = geom.Rect{X: x + d, Y: c.Y, W: width, H: y + 1 - c.Y}
			case 3:
				r = geom.Rect{X: x + d, Y: y, W: width, H: c.Bottom() - y}
			}
			l.Fill(r, geom.Radii{}, fg)
		}
	}
}

func drawDashedBox(l *paint.List, c geom.Rect, x, y float32, ch rune, fg theme.Color) {
	n := 2
	if ch < 0x254c {
		n = 3 + int(ch-0x2504)/4
	}
	thickness := float32(1)
	if ch%2 != 0 {
		thickness = 2
	}
	for i := range n {
		if (ch-0x2500)%4 < 2 {
			d := c.W / float32(n)
			l.Fill(geom.Rect{X: c.X + d*(float32(i)+0.12), Y: y, W: d * 0.76, H: thickness}, geom.Radii{}, fg)
		} else {
			d := c.H / float32(n)
			l.Fill(geom.Rect{X: x, Y: c.Y + d*(float32(i)+0.12), W: thickness, H: d * 0.76}, geom.Radii{}, fg)
		}
	}
}

var blockQuadrants = [...]uint8{4, 8, 1, 13, 9, 7, 11, 2, 6, 14}

func drawBlock(l *paint.List, c geom.Rect, ch rune, fg theme.Color) {
	switch {
	case ch == '▀':
		c.H /= 2
	case ch <= '█':
		h := c.H * float32(ch-'▁'+1) / 8
		c.Y, c.H = c.Bottom()-h, h
	case ch <= '▏':
		c.W *= float32('▏'-ch+1) / 8
	case ch == '▐':
		c.X, c.W = c.X+c.W/2, c.W/2
	case ch <= '▓':
		fg.A = uint8(uint16(fg.A) * uint16(ch-'░'+1) / 4)
	case ch == '▔':
		c.H /= 8
	case ch == '▕':
		c.X, c.W = c.Right()-c.W/8, c.W/8
	default:
		mask := blockQuadrants[ch-'▖']
		for i := range 4 {
			if mask&(1<<i) != 0 {
				l.Fill(geom.Rect{X: c.X + float32(i%2)*c.W/2, Y: c.Y + float32(i/2)*c.H/2, W: c.W / 2, H: c.H / 2}, geom.Radii{}, fg)
			}
		}
		return
	}
	l.Fill(c, geom.Radii{}, fg)
}

// boxArms stores left, right, up and down weights for the Unicode box glyphs.
var boxArms = [128][4]uint8{
	0x00: {1, 1, 0, 0}, // ─
	0x01: {2, 2, 0, 0}, // ━
	0x02: {0, 0, 1, 1}, // │
	0x03: {0, 0, 2, 2}, // ┃
	0x0c: {0, 1, 0, 1}, // ┌
	0x0d: {0, 2, 0, 1}, // ┍
	0x0e: {0, 1, 0, 2}, // ┎
	0x0f: {0, 2, 0, 2}, // ┏
	0x10: {1, 0, 0, 1}, // ┐
	0x11: {2, 0, 0, 1}, // ┑
	0x12: {1, 0, 0, 2}, // ┒
	0x13: {2, 0, 0, 2}, // ┓
	0x14: {0, 1, 1, 0}, // └
	0x15: {0, 2, 1, 0}, // ┕
	0x16: {0, 1, 2, 0}, // ┖
	0x17: {0, 2, 2, 0}, // ┗
	0x18: {1, 0, 1, 0}, // ┘
	0x19: {2, 0, 1, 0}, // ┙
	0x1a: {1, 0, 2, 0}, // ┚
	0x1b: {2, 0, 2, 0}, // ┛
	0x1c: {0, 1, 1, 1}, // ├
	0x1d: {0, 2, 1, 1}, // ┝
	0x1e: {0, 1, 2, 1}, // ┞
	0x1f: {0, 1, 1, 2}, // ┟
	0x20: {0, 1, 2, 2}, // ┠
	0x21: {0, 2, 2, 1}, // ┡
	0x22: {0, 2, 1, 2}, // ┢
	0x23: {0, 2, 2, 2}, // ┣
	0x24: {1, 0, 1, 1}, // ┤
	0x25: {2, 0, 1, 1}, // ┥
	0x26: {1, 0, 2, 1}, // ┦
	0x27: {1, 0, 1, 2}, // ┧
	0x28: {1, 0, 2, 2}, // ┨
	0x29: {2, 0, 2, 1}, // ┩
	0x2a: {2, 0, 1, 2}, // ┪
	0x2b: {2, 0, 2, 2}, // ┫
	0x2c: {1, 1, 0, 1}, // ┬
	0x2d: {2, 1, 0, 1}, // ┭
	0x2e: {1, 2, 0, 1}, // ┮
	0x2f: {2, 2, 0, 1}, // ┯
	0x30: {1, 1, 0, 2}, // ┰
	0x31: {2, 1, 0, 2}, // ┱
	0x32: {1, 2, 0, 2}, // ┲
	0x33: {2, 2, 0, 2}, // ┳
	0x34: {1, 1, 1, 0}, // ┴
	0x35: {2, 1, 1, 0}, // ┵
	0x36: {1, 2, 1, 0}, // ┶
	0x37: {2, 2, 1, 0}, // ┷
	0x38: {1, 1, 2, 0}, // ┸
	0x39: {2, 1, 2, 0}, // ┹
	0x3a: {1, 2, 2, 0}, // ┺
	0x3b: {2, 2, 2, 0}, // ┻
	0x3c: {1, 1, 1, 1}, // ┼
	0x3d: {2, 1, 1, 1}, // ┽
	0x3e: {1, 2, 1, 1}, // ┾
	0x3f: {2, 2, 1, 1}, // ┿
	0x40: {1, 1, 2, 1}, // ╀
	0x41: {1, 1, 1, 2}, // ╁
	0x42: {1, 1, 2, 2}, // ╂
	0x43: {2, 1, 2, 1}, // ╃
	0x44: {1, 2, 2, 1}, // ╄
	0x45: {2, 1, 1, 2}, // ╅
	0x46: {1, 2, 1, 2}, // ╆
	0x47: {2, 2, 2, 1}, // ╇
	0x48: {2, 2, 1, 2}, // ╈
	0x49: {2, 1, 2, 2}, // ╉
	0x4a: {1, 2, 2, 2}, // ╊
	0x4b: {2, 2, 2, 2}, // ╋
	0x50: {3, 3, 0, 0}, // ═
	0x51: {0, 0, 3, 3}, // ║
	0x52: {0, 3, 0, 1}, // ╒
	0x53: {0, 1, 0, 3}, // ╓
	0x54: {0, 3, 0, 3}, // ╔
	0x55: {3, 0, 0, 1}, // ╕
	0x56: {1, 0, 0, 3}, // ╖
	0x57: {3, 0, 0, 3}, // ╗
	0x58: {0, 3, 1, 0}, // ╘
	0x59: {0, 1, 3, 0}, // ╙
	0x5a: {0, 3, 3, 0}, // ╚
	0x5b: {3, 0, 1, 0}, // ╛
	0x5c: {1, 0, 3, 0}, // ╜
	0x5d: {3, 0, 3, 0}, // ╝
	0x5e: {0, 3, 1, 1}, // ╞
	0x5f: {0, 1, 3, 3}, // ╟
	0x60: {0, 3, 3, 3}, // ╠
	0x61: {3, 0, 1, 1}, // ╡
	0x62: {1, 0, 3, 3}, // ╢
	0x63: {3, 0, 3, 3}, // ╣
	0x64: {3, 3, 0, 1}, // ╤
	0x65: {1, 1, 0, 3}, // ╥
	0x66: {3, 3, 0, 3}, // ╦
	0x67: {3, 3, 1, 0}, // ╧
	0x68: {1, 1, 3, 0}, // ╨
	0x69: {3, 3, 3, 0}, // ╩
	0x6a: {3, 3, 1, 1}, // ╪
	0x6b: {1, 1, 3, 3}, // ╫
	0x6c: {3, 3, 3, 3}, // ╬
	0x6d: {0, 1, 0, 1}, // ╭
	0x6e: {1, 0, 0, 1}, // ╮
	0x6f: {1, 0, 1, 0}, // ╯
	0x70: {0, 1, 1, 0}, // ╰
	0x74: {1, 0, 0, 0}, // ╴
	0x75: {0, 0, 1, 0}, // ╵
	0x76: {0, 1, 0, 0}, // ╶
	0x77: {0, 0, 0, 1}, // ╷
	0x78: {2, 0, 0, 0}, // ╸
	0x79: {0, 0, 2, 0}, // ╹
	0x7a: {0, 2, 0, 0}, // ╺
	0x7b: {0, 0, 0, 2}, // ╻
	0x7c: {1, 2, 0, 0}, // ╼
	0x7d: {0, 0, 1, 2}, // ╽
	0x7e: {2, 1, 0, 0}, // ╾
	0x7f: {0, 0, 2, 1}, // ╿
}
