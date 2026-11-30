package terminal

import "github.com/tangoui/tango/ui/terminal/vt"

// ClipboardPolicy controls access to the local clipboard via OSC 52.
type ClipboardPolicy uint8

const (
	ClipboardDefault ClipboardPolicy = iota // writes allowed, reads denied
	ClipboardAllow
	ClipboardAsk
	ClipboardDeny
)

const (
	maxClipboardRequests = 8
	maxClipboardBytes    = 1 << 20
)

type clipboardRequests struct {
	read, write ClipboardPolicy
	ask         func(vt.ClipboardRequest, func(bool))
	queue       []vt.ClipboardRequest
	bytes       int
}

// collect runs under the VT lock and never calls application or platform code.
func (c *clipboardRequests) collect(req vt.ClipboardRequest) {
	switch c.policy(req) {
	case ClipboardAllow:
	case ClipboardAsk:
		if c.ask == nil {
			return
		}
	default:
		return
	}
	if len(c.queue) < maxClipboardRequests && c.bytes+len(req.Text) <= maxClipboardBytes {
		c.queue = append(c.queue, req)
		c.bytes += len(req.Text)
	}
}

func (c *clipboardRequests) policy(req vt.ClipboardRequest) ClipboardPolicy {
	if req.Read {
		if c.read == ClipboardDefault {
			return ClipboardDeny
		}
		return c.read
	}
	if c.write == ClipboardDefault {
		return ClipboardAllow
	}
	return c.write
}

type clipboardApproval struct {
	request           vt.ClipboardRequest
	resolved, allowed bool
}

// runClipboard runs on the UI thread. An async approval schedules a new frame,
// and only the requesting view can redeem it while mounted.
func (w *ViewW) runClipboard(reqs []vt.ClipboardRequest) {
	t := w.t
	vs := w.vs
	if w.c.Window() == nil || t.isClosing() {
		w.cancelClipboardApprovals()
		return
	}
	w.applyClipboardApprovals()
	for _, req := range reqs {
		if !w.clipboardStreamCurrent() {
			break
		}
		switch t.clipboard.policy(req) {
		case ClipboardAllow:
			w.applyClipboard(req)
		case ClipboardAsk:
			if len(vs.clipboardApprovals) == maxClipboardRequests {
				continue
			}
			approval := &clipboardApproval{request: req}
			vs.clipboardApprovals = append(vs.clipboardApprovals, approval)
			invalidate := w.c.Invalidator()
			t.clipboard.ask(req, func(allow bool) {
				if !approval.resolved {
					approval.resolved, approval.allowed = true, allow
					invalidate()
				}
			})
			w.applyClipboardApprovals()
		}
	}
}

func (w *ViewW) applyClipboardApprovals() {
	vs := w.vs
	keep := vs.clipboardApprovals[:0]
	for _, approval := range vs.clipboardApprovals {
		if !approval.resolved {
			keep = append(keep, approval)
			continue
		}
		if approval.allowed {
			w.applyClipboard(approval.request)
		}
		approval.request = vt.ClipboardRequest{}
	}
	clear(vs.clipboardApprovals[len(keep):])
	vs.clipboardApprovals = keep
}

func (w *ViewW) cancelClipboardApprovals() {
	for _, approval := range w.vs.clipboardApprovals {
		approval.request = vt.ClipboardRequest{}
		approval.resolved = true
	}
	w.vs.clipboardApprovals = nil
}

func (w *ViewW) applyClipboard(req vt.ClipboardRequest) {
	if w.t.isClosing() || !w.clipboardStreamCurrent() {
		return
	}
	if exited, _ := w.t.Exited(); exited {
		return
	}
	win := w.c.Window()
	if !req.Read {
		win.WriteClipboard(req.Text)
		return
	}
	reply := vt.EncodeClipboardReply(req.Selection, win.ReadClipboard())
	t := w.t
	if t.remote != nil {
		t.mu.Lock()
		defer t.mu.Unlock()
		if t.remote.generation != w.vs.remoteGeneration {
			return
		}
	}
	t.tryClipboardReply(reply)
}

func (w *ViewW) clipboardStreamCurrent() bool {
	t := w.t
	if t.remote == nil {
		return true
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.remote.generation == w.vs.remoteGeneration
}

// tryClipboardReply uses the protocol reply queue without blocking UI frames.
func (t *Terminal) tryClipboardReply(b []byte) {
	if len(b) == 0 {
		return
	}
	t.qmu.Lock()
	defer t.qmu.Unlock()
	if t.qclosed || t.isClosing() || t.rbytes > 0 && t.rbytes+len(b) > t.rlimit {
		return
	}
	t.queue = append(t.queue, queued{b: b, reply: true})
	t.rbytes += len(b)
	signal(t.wake)
}
