package main

import (
	"errors"
	"io"
	"sync"

	"github.com/tangoui/tango/ui/terminal"
	"github.com/tangoui/tango/ui/terminal/vt"
)

type demoUpdate struct {
	update terminal.Update
	bytes  []byte
}

// remoteDemo models an in-process daemon. The mutex orders its VT
// writes, authoritative resizes and publication of their updates.
type remoteDemo struct {
	mu       sync.Mutex
	daemon   *vt.Terminal
	viewport [4]int
	queue    []demoUpdate
	ready    chan struct{}
	closed   chan struct{}
	closer   sync.Once
}

func newRemoteDemo() (*remoteDemo, error) {
	const cols, rows = 48, 16
	c := &remoteDemo{
		daemon: vt.New(vt.Options{Cols: cols, Rows: rows}),
		ready:  make(chan struct{}, 1),
		closed: make(chan struct{}),
	}
	c.daemon.Write([]byte("\x1b]0;Tango Terminal · Remote Demo\x07\x1b[36mDaemon history restored\x1b[0m\r\n"))
	replay, err := c.daemon.AppendState(nil, vt.StateOptions{})
	if err != nil {
		return nil, err
	}
	c.enqueue(terminal.Update{Kind: terminal.UpdateStart, Cols: cols, Rows: rows, Replay: true}, nil)
	c.enqueue(terminal.Update{Kind: terminal.UpdateReplay}, replay)
	c.enqueue(terminal.Update{Kind: terminal.UpdateReplayEnd}, nil)
	c.output([]byte("\x1b[?2004hType text. Enter toggles the daemon width.\r\n> "))
	return c, nil
}

func (c *remoteDemo) enqueue(update terminal.Update, b []byte) {
	c.queue = append(c.queue, demoUpdate{update: update, bytes: b})
	select {
	case c.ready <- struct{}{}:
	default:
	}
}

func (c *remoteDemo) output(b []byte) {
	c.daemon.Write(b)
	c.enqueue(terminal.Update{Kind: terminal.UpdateOutput}, b)
}

func (c *remoteDemo) Read([]byte) (int, error) {
	return 0, errors.New("remote demo uses ReadUpdate")
}

func (c *remoteDemo) ReadUpdate(dst []byte) (int, terminal.Update, error) {
	for {
		select {
		case <-c.closed:
			return 0, terminal.Update{}, io.ErrClosedPipe
		default:
		}
		c.mu.Lock()
		if len(c.queue) != 0 {
			first := &c.queue[0]
			n, update := copy(dst, first.bytes), first.update
			first.bytes = first.bytes[n:]
			if len(first.bytes) == 0 {
				*first = demoUpdate{}
				c.queue = c.queue[1:]
			}
			c.mu.Unlock()
			return n, update, nil
		}
		c.mu.Unlock()
		select {
		case <-c.ready:
		case <-c.closed:
			return 0, terminal.Update{}, io.ErrClosedPipe
		}
	}
}

func (c *remoteDemo) Write(b []byte) (int, error) {
	select {
	case <-c.closed:
		return 0, io.ErrClosedPipe
	default:
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []byte
	for _, ch := range b {
		switch ch {
		case '\r':
			if len(out) != 0 {
				c.output(out)
				out = nil
			}
			cols, rows := c.daemon.Screen().Size()
			if cols == 48 {
				cols = 120
			} else {
				cols = 48
			}
			c.daemon.Resize(cols, rows)
			c.enqueue(terminal.Update{Kind: terminal.UpdateResize, Cols: cols, Rows: rows}, nil)
			out = append(out, "\r\n> "...)
		case '\b', 0x7f:
			out = append(out, "\b \b"...)
		default:
			out = append(out, ch)
		}
	}
	if len(out) != 0 {
		c.output(out)
	}
	return len(b), nil
}

func (c *remoteDemo) Resize(cols, rows, width, height int) error {
	c.mu.Lock()
	c.viewport = [4]int{cols, rows, width, height}
	c.mu.Unlock()
	return nil
}

func (c *remoteDemo) Close() error {
	c.closer.Do(func() { close(c.closed) })
	return nil
}
