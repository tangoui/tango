package vt

import (
	"bytes"
	"encoding/hex"
	"strconv"
)

var termcaps = map[string]string{
	"TN":     "xterm-256color",
	"Co":     "256",
	"RGB":    "",
	"Su":     "",
	"Smulx":  "\x1b[4:%p1%dm",
	"Setulc": "\x1b[58:2::%p1%{65536}%/%d:%p1%{256}%/%{255}%&%d:%p1%{255}%&%dm",
}

func (t *Terminal) replyTermcap(data []byte) {
	if t.reply == nil {
		return
	}
	for i := 0; i < 32 && len(data) > 0; i++ {
		name, rest, _ := bytes.Cut(data, []byte(";"))
		data = rest
		if len(name) == 0 || len(name) > 64 || len(name)%2 != 0 {
			continue
		}
		var decoded [32]byte
		n, err := hex.Decode(decoded[:], name)
		if err != nil {
			continue
		}
		value, found := termcaps[string(decoded[:n])]
		prefix := "\x1bP0+r"
		if found {
			prefix = "\x1bP1+r"
		}
		b := append(append(t.buf[:0], prefix...), name...)
		if value != "" {
			b = hex.AppendEncode(append(b, '='), []byte(value))
		}
		t.buf = append(b, '\x1b', '\\')
		t.sendReply(t.buf)
	}
}

// SetPixelSize updates the content dimensions used for terminal queries.
// A zero dimension means that the caller does not know the pixel size.
func (t *Terminal) SetPixelSize(width, height int) {
	t.widthPx, t.heightPx = max(width, 0), max(height, 0)
}

func (t *Terminal) replyNumbers(prefix string, suffix byte, values ...int) {
	if t.reply == nil {
		return
	}
	b := append(t.buf[:0], prefix...)
	for i, v := range values {
		if i != 0 {
			b = append(b, ';')
		}
		b = strconv.AppendInt(b, int64(v), 10)
	}
	if suffix == "y"[0] {
		b = append(b, "$"...)
	}
	t.buf = append(b, suffix)
	t.sendReply(t.buf)
}

func (t *Terminal) replyDA(private byte, p *Params) {
	if p.Len() > 1 || p.Get(0, 0) != 0 {
		return
	}
	switch private {
	case 0:
		t.sendReply([]byte("\x1b[?1;2c"))
	case '>':
		t.sendReply([]byte("\x1b[>0;276;0c"))
	case '=':
		t.sendReply([]byte("\x1bP!|00000000\x1b\\"))
	}
}

func (t *Terminal) replyDSR(dec bool, p *Params) {
	if p.Len() != 1 {
		return
	}
	switch p.Get(0, 0) {
	case 5:
		if !dec {
			t.sendReply([]byte("\x1b[0n"))
		}
	case 6:
		x, y := t.cx, t.cy
		if t.margins.origin {
			x = max(x-t.margins.left, 0)
			y = max(y-t.margins.top, 0)
		}
		prefix := "\x1b["
		if dec {
			prefix += "?"
		}
		t.replyNumbers(prefix, 'R', y+1, x+1)
	case 15:
		if dec {
			t.sendReply([]byte("\x1b[?13n"))
		}
	case 25:
		if dec {
			t.sendReply([]byte("\x1b[?21n"))
		}
	case 26:
		if dec {
			t.sendReply([]byte("\x1b[?27;1;0;0n"))
		}
	}
}

func (t *Terminal) replyMode(dec bool, p *Params) {
	if p.Len() > 1 {
		return
	}
	n := p.Get(0, 0)
	status := 0
	if on, known := t.mode(n, dec); known {
		status = 2
		if on {
			status = 1
		}
	} else if dec && n == 2 {
		status = 3 // ANSI operation is permanent (VT52 is unavailable).
	}
	prefix := "\x1b["
	if dec {
		prefix += "?"
	}
	t.replyNumbers(prefix, 'y', n, status)
}

func (t *Terminal) replyWindow(p *Params) {
	if p.Len() != 1 {
		return
	}
	switch p.Get(0, 0) {
	case 14:
		t.replyNumbers("\x1b[", 't', 4, t.heightPx, t.widthPx)
	case 16:
		t.replyNumbers("\x1b[", 't', 6, t.heightPx/t.rows, t.widthPx/t.cols)
	case 18:
		t.replyNumbers("\x1b[", 't', 8, t.rows, t.cols)
	}
}
