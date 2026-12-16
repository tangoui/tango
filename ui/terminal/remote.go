package terminal

import (
	"errors"
	"fmt"
	"time"

	"github.com/tangoui/tango/ui/terminal/vt"
)

// RemoteConn provides updates from the terminal that owns the PTY. The
// view calls ReadUpdate in one goroutine and uses Conn for input, local
// viewport reports and closure. Close must also unblock ReadUpdate.
type RemoteConn interface {
	Conn
	// ReadUpdate returns the next update in stream order. For output
	// and replay fragments, bytes are written into dst and n may be any
	// value from zero to len(dst). Metadata updates have n == 0.
	// An update and an error may be returned together. The update is
	// handled first. Zero n and a zero Update carry no data.
	ReadUpdate(dst []byte) (n int, update Update, err error)
}

// UpdateKind identifies the next item in a remote terminal stream.
type UpdateKind uint8

const (
	UpdateOutput    UpdateKind = iota // live program bytes
	UpdateStart                       // begin or replace a stream
	UpdateReplay                      // trusted replay prelude fragment
	UpdateReplayEnd                   // validate and publish the prelude
	UpdateResize                      // new size of the authoritative grid
)

// Update carries remote stream metadata. Cell and pixel sizes apply to
// UpdateStart and UpdateResize. Both cell dimensions must be positive.
// Each pixel dimension may be zero when unknown. Replay applies to
// UpdateStart and announces a prelude followed by UpdateReplayEnd.
type Update struct {
	Kind              UpdateKind
	Cols, Rows        int
	WidthPx, HeightPx int
	Replay            bool
}

// RemoteOptions configures a terminal made by NewRemote.
type RemoteOptions struct {
	// AllowReplies enables automatic VT replies and the configured OSC 52
	// clipboard policies. The default suppresses both for an observer.
	AllowReplies bool
	// OnReplayError receives recoverable prelude failures, once per
	// failed stream. It runs on the read goroutine outside the terminal
	// lock after a blank VT has taken the previous stream's place.
	// Return promptly. Schedule a reconnect or Close asynchronously.
	OnReplayError func(error)
}

type remoteTerminal struct {
	conn       RemoteConn
	options    vt.Options
	replayErr  func(error)
	baseColors *vt.Colors

	// The read goroutine is the sole writer. The view reads generation
	// with the terminal lock held to discard coordinates after a swap.
	generation        uint64
	widthPx, heightPx int
	started           bool
	candidate         *vt.Terminal
	complete          bool
	rejected          bool
}

// NewRemote constructs a terminal whose grid follows its RemoteConn.
// Options.Conn must implement RemoteConn. Call Start or attach it to a
// View as usual. The same connection can deliver another UpdateStart
// after reconnecting and the existing view will follow the new stream.
func NewRemote(o Options, remote RemoteOptions) (*Terminal, error) {
	conn, ok := o.Conn.(RemoteConn)
	if !ok {
		return nil, errors.New("terminal: NewRemote requires a RemoteConn")
	}
	t := newTerminal(o)
	options := vt.Options{
		Cols: defaultCols, Rows: defaultRows,
		Scrollback: o.Scrollback, OnEvent: o.OnEvent,
	}
	if remote.AllowReplies {
		options.Reply = t.reply
		options.Clipboard = t.clipboard.collect
	}
	t.remote = &remoteTerminal{conn: conn, options: options, replayErr: remote.OnReplayError}
	t.vt = vt.New(options)
	return t, nil
}

var errIncompleteReplay = errors.New("terminal: incomplete remote replay prelude")

func (t *Terminal) readRemote(invalidate func()) {
	r := t.remote
	buf := make([]byte, readBufSize)
	var err error
	for err == nil {
		var n int
		var update Update
		n, update, err = r.conn.ReadUpdate(buf)
		if n < 0 || n > len(buf) {
			err = fmt.Errorf("terminal: invalid remote update length %d", n)
			break
		}
		if n == 0 && update == (Update{}) {
			continue
		}
		if update.Kind != UpdateReplay && update.Kind != UpdateReplayEnd {
			t.abandonRemoteReplay(true)
		}
		present, updateErr := t.applyRemoteUpdate(update, buf[:n])
		if present {
			invalidate()
			t.views.Notify()
		}
		if updateErr != nil {
			err = updateErr
		}
	}
	t.abandonRemoteReplay(!t.isClosing())
	t.finishRead(err, invalidate)
}

func (t *Terminal) abandonRemoteReplay(notify bool) {
	// Only the read goroutine changes candidate. Most updates are live
	// output and need no additional lock before feeding the bytes.
	if t.remote.candidate == nil {
		return
	}
	t.mu.Lock()
	t.remote.rejectReplay()
	t.mu.Unlock()
	if notify && t.remote.replayErr != nil {
		t.remote.replayErr(errIncompleteReplay)
	}
}

func (r *remoteTerminal) rejectReplay() {
	r.candidate, r.complete, r.rejected = nil, false, true
}

func (t *Terminal) applyRemoteUpdate(update Update, b []byte) (bool, error) {
	r := t.remote
	switch update.Kind {
	case UpdateOutput, UpdateReplay:
	case UpdateStart, UpdateReplayEnd, UpdateResize:
		if len(b) != 0 {
			return false, errors.New("terminal: remote metadata update carried bytes")
		}
	default:
		return false, fmt.Errorf("terminal: unknown remote update kind %d", update.Kind)
	}
	if !r.started && update.Kind != UpdateStart {
		return false, errors.New("terminal: remote update before stream start")
	}
	if update.Kind == UpdateStart || update.Kind == UpdateResize {
		// Keep allocations within the replay codec's cell limit. Divide
		// by the row count to validate without overflowing int.
		const maxCells = 16 << 20
		if update.Cols <= 0 || update.Rows <= 0 || update.Cols > maxCells/update.Rows ||
			update.WidthPx < 0 || update.HeightPx < 0 {
			return false, fmt.Errorf("terminal: invalid remote size %d×%d (%d×%d px)",
				update.Cols, update.Rows, update.WidthPx, update.HeightPx)
		}
	}
	if update.Kind == UpdateOutput {
		return t.feedRemote(b), nil
	}
	var replayErr error
	t.mu.Lock()
	present := false
	switch update.Kind {
	case UpdateStart:
		r.started, r.rejected = true, false
		r.options.Cols, r.options.Rows = update.Cols, update.Rows
		t.replaceRemoteVT(vt.New(r.options))
		t.setRemotePixelSize(update)
		if update.Replay {
			r.candidate = vt.NewReplayTarget(r.options, func(err error) { r.complete = err == nil })
			r.candidate.SetPixelSize(update.WidthPx, update.HeightPx)
			if r.baseColors != nil {
				r.candidate.SetBaseColors(*r.baseColors)
			}
		}
		present = true
	case UpdateReplay, UpdateReplayEnd:
		if r.rejected {
			break
		}
		if r.candidate == nil {
			t.mu.Unlock()
			return false, errors.New("terminal: unexpected remote replay update")
		}
		if update.Kind == UpdateReplay {
			replayErr = r.candidate.WriteReplay(b)
		} else if r.complete {
			t.replaceRemoteVT(r.candidate)
			r.candidate, r.complete = nil, false
			t.updateSyncTimerLocked()
			present = true
		} else {
			replayErr = errIncompleteReplay
		}
		if replayErr != nil {
			r.rejectReplay()
		}
	case UpdateResize:
		t.vt.Resize(update.Cols, update.Rows)
		t.setRemotePixelSize(update)
		t.echo = echoState{}
		present = t.updateSyncTimerLocked()
	}
	t.mu.Unlock()
	if replayErr != nil && r.replayErr != nil {
		r.replayErr(replayErr)
	}
	return present, nil
}

func (t *Terminal) setRemotePixelSize(update Update) {
	t.remote.widthPx, t.remote.heightPx = update.WidthPx, update.HeightPx
	t.vt.SetPixelSize(update.WidthPx, update.HeightPx)
}

// replaceRemoteVT installs a new grid with the lock held.
func (t *Terminal) replaceRemoteVT(v *vt.Terminal) {
	t.stopSyncTimerLocked()
	t.pending = nil
	t.clipboard.queue, t.clipboard.bytes = nil, 0
	t.echo = echoState{}
	t.prompt = promptNavigation{}
	t.vt = v
	t.remote.generation++
	if t.remote.baseColors != nil {
		v.SetBaseColors(*t.remote.baseColors)
	}
}

func (t *Terminal) feedRemote(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	waitStart := time.Now()
	t.mu.Lock()
	t.perf.feedLockWait.Add(uint64(time.Since(waitStart)))
	t.perf.feedBytes.Add(uint64(len(b)))
	t.perf.feedBatches.Add(1)
	t.vt.Write(b)
	present := t.updateSyncTimerLocked() || len(t.clipboard.queue) > 0
	if t.echoEnabled {
		t.dropStaleEcho()
		t.echo.output(t.vt, b, time.Now())
	}
	pending := t.pending
	t.pending = nil
	t.mu.Unlock()
	for _, reply := range pending {
		if !t.queueReply(reply) {
			break
		}
	}
	return present
}
