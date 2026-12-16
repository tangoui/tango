package terminal

import (
	"github.com/tangoui/tango/ui/internal/scopewake"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tangoui/tango/ui/terminal/vt"
)

// Conn is the other end of a terminal: the program's output and input
// streams.
type Conn interface {
	io.Reader // the program's output
	io.Writer // input to the program: keys, pastes and replies
	// Resize tells the program the terminal's new size in cells and
	// pixels.
	Resize(cols, rows, widthPx, heightPx int) error
	// Close closes the connection. It must unblock a pending Read and a
	// pending Write, as closing an os.File, a pipe or a net.Conn does;
	// [Terminal.Close] waits for both to return.
	Close() error
}

// Options configures a [Terminal].
type Options struct {
	Conn Conn
	// Scrollback is the number of lines kept after they scroll off the
	// top. 0 means the default, 10 000; a negative value keeps none.
	Scrollback int
	// PredictiveEcho enables speculative display for this terminal. See
	// [Terminal.SetPredictiveEcho].
	PredictiveEcho bool
	// OnExit is called once, from the read goroutine, when the read loop
	// ends: err is nil at EOF or when [Terminal.Close] ended it,
	// otherwise the read error. It may call [Terminal.Close].
	OnExit func(err error)
	// OnEvent receives program events synchronously during VT writes with
	// the terminal lock held. It must be nonblocking and must not reenter
	// the terminal.
	OnEvent                       func(vt.Event)
	ClipboardRead, ClipboardWrite ClipboardPolicy
	// OnClipboardRequest handles ClipboardAsk on the UI thread. Call
	// decide once on that thread. No decision leaves the request denied.
	OnClipboardRequest func(req vt.ClipboardRequest, decide func(bool))
}

const (
	// readBufSize is the size of each read-loop batch. A Reader returns
	// as soon as data is available, so the larger buffer reduces syscalls
	// without waiting for more output.
	readBufSize = 256 << 10
	// maxLockBytes bounds how much output the read loop feeds the
	// emulator in one hold of the lock, so the UI never waits long.
	maxLockBytes = 256 << 10
	// sendQueueBytes bounds the input (Send) queued for the program
	// while it is not reading it.
	sendQueueBytes = 8 << 20
	// replyQueueBytes bounds the replies queued for the program. Replies
	// have their own allowance, so queued input never stalls the read
	// loop: a program blocked writing output (echoing a paste) while its
	// input queue is full must still have its output read.
	replyQueueBytes = 64 << 10
)

// Size of the emulator before [Terminal.Start].
const defaultCols, defaultRows = 80, 24

// Terminal connects a [Conn] to a [vt.Terminal]. A read goroutine feeds
// the program's output to the emulator under a mutex; the view holds the
// same mutex, via [Terminal.Lock], while it reads the emulator.
//
// Replies the emulator generates (cursor position reports and the like)
// and the input [Terminal.Send] is given go to the program through one
// FIFO queue drained by a writer goroutine, so neither the read loop nor
// the UI thread ever waits for the program to read its input, and replies
// and input reach the program in the order they were made.
type Terminal struct {
	views scopewake.Listeners
	mu    sync.Mutex // guards vt, pending and predictive echo
	vt    *vt.Terminal
	// pending collects replies made during vt.Write; the read loop
	// queues them once it has released mu.
	pending           [][]byte
	echo              echoState
	echoEnabled       bool
	echoReset         atomic.Bool // raw sends bypass the emulator lock
	invalidate        func()
	widthPx, heightPx int
	resizeVersion     uint64
	focusedView       *viewState // guarded by mu
	prompt            promptNavigation
	syncTimer         *time.Timer
	syncVersion       uint64
	syncEpoch         uint64
	clipboard         clipboardRequests
	remote            *remoteTerminal

	conn   Conn
	onExit func(error)
	done   chan struct{} // closed by Close before it closes conn
	wg     sync.WaitGroup

	// The write queue (see Send). qmu guards it; wake tells the writer
	// that the queue is not empty, space tells a waiting reply that the
	// writer took a reply. qclosed: the writer is gone (the read loop
	// ended or Close), queued and new bytes are dropped. Input and
	// replies share the FIFO but are counted against separate limits:
	// qbytes/qlimit for input, rbytes/rlimit for replies.
	qmu       sync.Mutex
	queue     []queued
	qbytes    int
	qlimit    int // sendQueueBytes; tests lower it
	rbytes    int
	rlimit    int // replyQueueBytes; tests lower it
	qclosed   bool
	readEnded bool
	sendDrops int // Sends dropped because the queue was full
	wake      chan struct{}
	space     chan struct{}

	// smu guards the lifecycle state. It is separate from mu so that
	// Exited and Close work while the view holds the lock. Lock order:
	// smu is never held while taking mu (the view may call Exited with
	// mu held).
	smu     sync.Mutex
	started bool
	closing bool
	exited  bool
	exitErr error

	closeOnce sync.Once
	closeErr  error // set once by Close
	resizeMu  sync.Mutex
	perf      perfCounters
}

// New returns a Terminal for o.Conn. It does not start reading; the
// view calls [Terminal.Start] once it knows its size.
func New(o Options) *Terminal {
	t := newTerminal(o)
	t.vt = vt.New(vt.Options{
		Cols:       defaultCols,
		Rows:       defaultRows,
		Scrollback: o.Scrollback,
		Reply:      t.reply,
		OnEvent:    o.OnEvent,
		Clipboard:  t.clipboard.collect,
	})
	return t
}

func newTerminal(o Options) *Terminal {
	return &Terminal{
		conn:        o.Conn,
		echoEnabled: o.PredictiveEcho,
		onExit:      o.OnExit,
		done:        make(chan struct{}),
		qlimit:      sendQueueBytes,
		rlimit:      replyQueueBytes,
		wake:        make(chan struct{}, 1),
		space:       make(chan struct{}, 1),
		clipboard:   clipboardRequests{read: o.ClipboardRead, write: o.ClipboardWrite, ask: o.OnClipboardRequest},
	}
}

// reply is the emulator's Reply callback. It runs during vt.Write with
// mu held, so it only copies b; b is not valid after the call.
// OnChange registers a callback for incoming terminal output and exit.
func (t *Terminal) OnChange(fn func()) func() { return t.views.Add(fn) }

func (t *Terminal) reply(b []byte) {
	t.pending = append(t.pending, append([]byte(nil), b...))
}

// Start sizes the emulator and the program to cols×rows and starts the
// read loop. invalidate is called, from the read goroutine, after each
// batch of output; it must be safe to call from any goroutine. Start
// does nothing if the Terminal was already started or closed.
//
// The initial Conn.Resize error is ignored: the program then simply runs
// at the Conn's previous size, and a failing Conn also fails Read, which
// ends the loop and reports the error through OnExit.
func (t *Terminal) Start(cols, rows int, invalidate func()) {
	t.smu.Lock()
	if t.started || t.closing {
		t.smu.Unlock()
		return
	}
	t.started = true
	t.smu.Unlock()

	if invalidate == nil {
		invalidate = func() {}
	}
	t.mu.Lock()
	if t.remote == nil {
		t.vt.Resize(cols, rows)
	}
	t.echo = echoState{}
	t.invalidate = invalidate
	t.mu.Unlock()

	// Resize outside smu. Close marks closing and closes the Conn before
	// waiting for resizeMu, so a blocking platform resize is unblocked.
	t.resizeConn(cols, rows, 0, 0)
	t.smu.Lock()
	defer t.smu.Unlock()
	if t.closing {
		return
	}
	t.wg.Add(2)
	go t.writeLoop()
	if t.remote == nil {
		go t.readLoop(invalidate)
	} else {
		go t.readRemote(invalidate)
	}
}

// readLoop feeds the program's output to the emulator until Read fails.
//
// A Read error counts as caused by Close, and is reported as nil, when
// done is already closed when the loop sees the error; Close closes
// done before it closes the Conn. An error that arrives before Close is
// reported as is, except in the narrow window where Close begins between
// Read returning it and the check, where it is reported as nil.
func (t *Terminal) readLoop(invalidate func()) {
	buf := make([]byte, readBufSize)
	var err error
	for {
		var n int
		n, err = t.conn.Read(buf)
		if n > 0 {
			if t.feed(buf[:n]) {
				invalidate()
				t.views.Notify()
			}
		}
		if err != nil {
			break
		}
	}
	t.finishRead(err, invalidate)
}

func (t *Terminal) finishRead(err error, invalidate func()) {
	if err == io.EOF || t.isClosing() {
		err = nil
	}
	t.mu.Lock()
	t.stopSyncTimerLocked()
	t.vt.EndSynchronizedOutput()
	t.mu.Unlock()
	// The writer drains what is queued, then stops.
	t.qmu.Lock()
	t.readEnded = true
	t.qmu.Unlock()
	signal(t.wake)

	t.smu.Lock()
	t.exited, t.exitErr = true, err
	t.smu.Unlock()
	invalidate()
	t.views.Notify()
	// Done before OnExit, so OnExit may call Close without deadlock.
	t.wg.Done()
	if t.onExit != nil {
		t.onExit(err)
	}
}

// isClosing reports whether Close has begun.
func (t *Terminal) isClosing() bool {
	select {
	case <-t.done:
		return true
	default:
		return false
	}
}

// SendResult reports how much interactive input was accepted.
type SendResult struct {
	AcceptedBytes int
	Truncated     bool
}

// SendInput queues interactive input without consuming the reserved key
// allowance with a large paste. Small protocol inputs can use the reserve;
// larger payloads must fit the normal queue limit or are rejected whole.
func (t *Terminal) SendInput(b []byte) SendResult {
	t.echoReset.Store(true)
	return t.queueInput(b)
}

func (t *Terminal) queueInput(b []byte) SendResult {
	if len(b) == 0 || t.isClosing() {
		return SendResult{}
	}
	t.qmu.Lock()
	reserve := min(replyQueueBytes, max(t.qlimit/8, 1))
	limit := t.qlimit
	if len(b) <= 256 {
		limit += reserve
	}
	if t.qclosed || t.qbytes+len(b) > limit {
		if !t.qclosed {
			t.sendDrops++
		}
		t.qmu.Unlock()
		return SendResult{Truncated: true}
	}
	t.queue = append(t.queue, queued{b: append([]byte(nil), b...)})
	t.qbytes += len(b)
	t.qmu.Unlock()
	signal(t.wake)
	return SendResult{AcceptedBytes: len(b)}
}

// queued is an entry of the write queue.
type queued struct {
	b     []byte
	reply bool // counted in rbytes, else in qbytes
}

// feed writes b to the emulator, holding mu for at most maxLockBytes at
// a time, then queues the replies it produced for the writer. A reply
// that does not fit in the reply allowance makes the read loop wait for
// the writer to take queued replies, never with mu held, so a program
// that floods queries without reading its input is slowed down rather
// than growing the queue. Queued input does not count against the
// allowance. After Close, replies are dropped instead.
func (t *Terminal) feed(b []byte) (present bool) {
	for len(b) > 0 {
		n := min(len(b), maxLockBytes)
		waitStart := time.Now()
		t.mu.Lock()
		t.perf.feedLockWait.Add(uint64(time.Since(waitStart)))
		t.perf.feedBytes.Add(uint64(n))
		t.perf.feedBatches.Add(1)
		oldCols, oldRows := t.vt.Screen().Size()
		t.vt.Write(b[:n])
		present = t.updateSyncTimerLocked() || present || len(t.clipboard.queue) > 0
		cols, rows := t.vt.Screen().Size()
		var version uint64
		wpx, hpx := t.widthPx, t.heightPx
		if cols != oldCols || rows != oldRows {
			wpx, hpx = wpx*cols/oldCols, hpx*rows/oldRows
			version = t.setPixelSizeLocked(wpx, hpx)
		}
		if t.echoEnabled {
			t.dropStaleEcho()
			t.echo.output(t.vt, b[:n], time.Now())
		}
		pending := t.pending
		t.pending = nil
		t.mu.Unlock()
		if version != 0 {
			t.resizeConnVersion(cols, rows, wpx, hpx, version)
		}
		b = b[n:]
		for _, r := range pending {
			if !t.queueReply(r) {
				return present
			}
		}
	}
	return present
}

const syncOutputTimeout = time.Second

// updateSyncTimerLocked reports whether a new presentation is available.
func (t *Terminal) updateSyncTimerLocked() bool {
	if !t.vt.Modes().SyncOutput {
		t.stopSyncTimerLocked()
		return true
	}
	version := t.vt.Snapshot().Version
	if t.syncTimer != nil && t.syncVersion == version {
		return false
	}
	t.stopSyncTimerLocked()
	t.syncVersion = version
	epoch := t.syncEpoch
	t.syncTimer = time.AfterFunc(syncOutputTimeout, func() {
		t.mu.Lock()
		active := t.syncTimer != nil && t.syncEpoch == epoch && !t.isClosing()
		invalidate := t.invalidate
		if active {
			t.syncTimer = nil
			t.vt.EndSynchronizedOutput()
		}
		t.mu.Unlock()
		if active && invalidate != nil {
			invalidate()
			t.views.Notify()
		}
	})
	return true
}

func (t *Terminal) stopSyncTimerLocked() {
	if t.syncTimer != nil {
		t.syncTimer.Stop()
		t.syncTimer = nil
		t.syncEpoch++
	}
}

// signal wakes the goroutine waiting on ch, if any.
func signal(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

// queueReply queues reply r, waiting while the reply allowance is used
// up. It reports false once the writer is gone.
func (t *Terminal) queueReply(r []byte) bool {
	for {
		t.qmu.Lock()
		if t.qclosed {
			t.qmu.Unlock()
			return false
		}
		if t.rbytes == 0 || t.rbytes+len(r) <= t.rlimit {
			t.queue = append(t.queue, queued{b: r, reply: true})
			t.rbytes += len(r)
			t.qmu.Unlock()
			signal(t.wake)
			return true
		}
		t.qmu.Unlock()
		select {
		case <-t.space:
		case <-t.done:
			return false
		}
	}
}

// writeLoop writes the queue to the program, in order, until Close, or
// until the read loop has ended and the queue is empty. A Write in
// progress at Close returns because Close closes the Conn. Write errors
// are ignored: a broken Conn also ends the read loop.
func (t *Terminal) writeLoop() {
	defer t.wg.Done()
	for {
		t.qmu.Lock()
		if len(t.queue) == 0 {
			if t.readEnded {
				t.qclosed = true
				t.qmu.Unlock()
				return
			}
			t.qmu.Unlock()
			select {
			case <-t.wake:
				continue
			case <-t.done:
				return
			}
		}
		e := t.queue[0]
		t.queue[0] = queued{}
		t.queue = t.queue[1:]
		if e.reply {
			t.rbytes -= len(e.b)
		} else {
			t.qbytes -= len(e.b)
		}
		t.qmu.Unlock()
		if e.reply {
			signal(t.space)
		}
		select {
		case <-t.done:
			return
		default:
		}
		t.conn.Write(e.b)
	}
}

// Snapshot returns a read-only copy of the emulator state for painting.
// The VT lock is held only while copying; callers must release the returned
// snapshot when done.
func (t *Terminal) Snapshot() vt.Snapshot {
	t.mu.Lock()
	s := t.vt.Snapshot()
	t.mu.Unlock()
	t.perf.snapshotBytes.Store(uint64(snapshotBytes(s)))
	return s
}

func snapshotBytes(s vt.Snapshot) int {
	n := len(s.StylesData) * 12
	for _, row := range s.Rows {
		n += len(row.Cells) * 8
		for _, marks := range row.Combining {
			n += 8 + len(marks.Runes)*4
		}
	}
	return n
}

// Lock locks the emulator and returns it. The caller must call
// [Terminal.Unlock] when done and must not keep the pointer past it.
func (t *Terminal) Lock() *vt.Terminal {
	t.mu.Lock()
	return t.vt
}

// Unlock unlocks the emulator locked by [Terminal.Lock].
func (t *Terminal) Unlock() { t.mu.Unlock() }

// Send queues b, encoded input such as keys or a paste, for the
// program and returns at once; the writer goroutine writes it after the
// replies and input queued before it. b is copied. At most 8 MB of input
// is queued: while the program is not reading its input, a Send that
// does not fit is dropped whole (never split, so no escape sequence is
// cut). Replies have an allowance of their own, so queued input never
// keeps the program's output from being read. Input sent before Start waits for it; input sent after Close, or
// after the program's output has ended, is dropped.
func (t *Terminal) Send(b []byte) {
	t.echoReset.Store(true)
	if len(b) == 0 || t.isClosing() {
		return
	}
	t.qmu.Lock()
	if t.qclosed || t.qbytes+len(b) > t.qlimit {
		if !t.qclosed {
			t.sendDrops++
		}
		t.qmu.Unlock()
		return
	}
	t.queue = append(t.queue, queued{b: append([]byte(nil), b...)})
	t.qbytes += len(b)
	t.qmu.Unlock()
	signal(t.wake)
}

// resizeConn calls Conn.Resize unless Close has begun. It does not hold
// smu across the call, so a blocking platform resize cannot block Close:
// Close marks closing, closes the Conn (which unblocks the call) and then
// waits for resizeMu. A call that passed the check just before Close
// began may therefore reach a Conn that Close has just closed; the Conn
// returns an error, which is ignored. No call starts once Close has
// returned.
func (t *Terminal) resizeConn(cols, rows, wpx, hpx int) {
	t.resizeConnVersion(cols, rows, wpx, hpx, 0)
}

func (t *Terminal) resizeConnVersion(cols, rows, wpx, hpx int, version uint64) {
	t.resizeMu.Lock()
	defer t.resizeMu.Unlock()
	if version != 0 {
		t.mu.Lock()
		current := t.resizeVersion == version
		t.mu.Unlock()
		if !current {
			return
		}
	}
	t.smu.Lock()
	closing := t.closing
	t.smu.Unlock()
	if !closing {
		t.conn.Resize(cols, rows, wpx, hpx)
	}
}

func (t *Terminal) setPixelSizeLocked(wpx, hpx int) uint64 {
	t.widthPx, t.heightPx = wpx, hpx
	t.vt.SetPixelSize(wpx, hpx)
	t.resizeVersion++
	return t.resizeVersion
}

// Resize resizes the emulator to cols×rows cells and tells the program
// the new size, in cells and pixels. A Conn implementation must let Close
// unblock a concurrent Resize; Resize is never called while holding the
// lifecycle mutex. A Conn error is ignored. Resize does nothing after
// Close has returned; one that races Close may still reach the Conn after
// it was closed (see resizeConn).
func (t *Terminal) Resize(cols, rows, wpx, hpx int) {
	if t.isClosing() {
		return
	}
	t.mu.Lock()
	var version uint64
	if t.remote == nil {
		t.vt.Resize(cols, rows)
		version = t.setPixelSizeLocked(wpx, hpx)
	} else {
		// A remote connection receives local viewport reports, while
		// its ordered stream controls the emulator's cell and pixel sizes.
		t.resizeVersion++
		version = t.resizeVersion
	}
	t.echo = echoState{}
	t.mu.Unlock()
	t.resizeConnVersion(cols, rows, wpx, hpx, version)
}

// Exited reports whether the read loop has ended and, if it ended with
// an error other than EOF, the error. It does not take the emulator lock.
func (t *Terminal) Exited() (bool, error) {
	t.smu.Lock()
	defer t.smu.Unlock()
	return t.exited, t.exitErr
}

// Close stops the writer, closes the Conn and waits for the read loop
// and the writer to end; it relies on Conn.Close unblocking a pending
// Read and Write. It is safe to call more than once, concurrently,
// before Start and from OnExit; every call returns the first call's
// result.
func (t *Terminal) Close() error {
	t.closeOnce.Do(func() {
		t.smu.Lock()
		t.closing = true
		close(t.done) // before conn.Close: see readLoop
		t.smu.Unlock()
		t.closeErr = t.conn.Close()
		t.resizeMu.Lock()
		t.resizeMu.Unlock()
		t.wg.Wait()
		t.qmu.Lock()
		t.qclosed, t.queue, t.qbytes, t.rbytes = true, nil, 0, 0
		t.qmu.Unlock()
	})
	return t.closeErr
}
