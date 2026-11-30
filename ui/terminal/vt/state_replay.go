package vt

import (
	"bytes"
	"encoding/base64"
	"errors"
)

// StateOptions configures the amount of history included in a replay.
type StateOptions struct {
	// MaxHistory keeps only the most recent N scrollback lines. Zero keeps
	// all retained history and a negative value keeps none. The active
	// grid, scrollback capacity and any frozen synchronized view are
	// preserved.
	MaxHistory int
}

const (
	replayPrefix    = "\x1bP>1+z"
	replayEnd       = "\x1b\\"
	replayBlock     = 48 << 10
	replayBlockText = replayBlock / 3 * 4
	replayBytes     = 128 << 20
	replayCells     = 16 << 20
)

var (
	replayBase64      = base64.StdEncoding.Strict()
	errReplayState    = errors.New("vt: invalid replay state or replay limits exceeded")
	errReplayFrame    = errors.New("vt: invalid replay frame or unsupported replay version")
	errReplayTrailing = errors.New("vt: unexpected bytes after replay prelude")
)

// AppendState appends a replay prelude for a same-size [NewReplayTarget].
// Serialize the call with terminal access and resume with the PTY bytes
// immediately following the capture. Version 1 limits the decoded prelude
// to 128 MiB and the sum of its grids to 16 Mi cells. An error leaves dst
// unchanged.
func (t *Terminal) AppendState(dst []byte, options StateOptions) ([]byte, error) {
	payload := t.encodeReplay(options)
	if payload == nil {
		return dst, errReplayState
	}
	for len(payload) != 0 {
		block := min(len(payload), replayBlock)
		dst = append(dst, replayPrefix...)
		dst = replayBase64.AppendEncode(dst, payload[:block])
		dst = append(dst, replayEnd...)
		payload = payload[block:]
	}
	dst = append(dst, replayPrefix...)
	return append(dst, replayEnd...), nil
}

// NewReplayTarget returns a terminal that expects one trusted prelude from
// [Terminal.AppendState] at the start of its first nonempty [Terminal.Write].
// Write also accepts subsequent PTY bytes, including in the same call
// that finishes the prelude. Feed PTY output only after the trusted prelude.
//
// done, if provided, runs synchronously once on installation or rejection.
// It must not reenter the terminal. Discard the terminal if the prelude is
// rejected or the connection ends before it arrives in full.
func NewReplayTarget(o Options, done func(error)) *Terminal {
	t := New(o)
	t.replay = &replayReceiver{done: done}
	return t
}

// WriteReplay consumes a fragment containing only a trusted replay prelude.
// Use it with [NewReplayTarget] and use [Terminal.Write] for live output
// after the prelude completes. Trailing bytes in the final fragment are
// rejected before installation. A nonempty fragment after installation
// also returns an error.
func (t *Terminal) WriteReplay(b []byte) error {
	if len(b) == 0 {
		return nil
	}
	r := t.replay
	if r == nil {
		return errReplayTrailing
	}
	r.strict = true
	t.consumeReplay(b)
	r.strict = false
	return r.err
}

type replayReceiver struct {
	done func(error)
	// prefix is the number of matched bytes of the current DCS introducer.
	prefix         int
	sawESC         bool
	strict         bool
	err            error
	frame, payload []byte
}

// consumeReplay consumes only the prelude, returning any PTY bytes that
// follow it after the validated state has been installed.
func (t *Terminal) consumeReplay(input []byte) []byte {
	r := t.replay
	if r.err != nil {
		return nil
	}
	for len(input) != 0 {
		if r.prefix < len(replayPrefix) {
			n := min(len(input), len(replayPrefix)-r.prefix)
			if string(input[:n]) != replayPrefix[r.prefix:r.prefix+n] {
				r.reject(errReplayFrame)
				return nil
			}
			input, r.prefix = input[n:], r.prefix+n
			continue
		}
		if !r.sawESC {
			n := bytes.IndexByte(input, 0x1b)
			if n < 0 {
				n = len(input)
			}
			if n > replayBlockText-len(r.frame) {
				r.reject(errReplayFrame)
				return nil
			}
			r.frame = append(r.frame, input[:n]...)
			if n == len(input) {
				return nil
			}
			input, r.sawESC = input[n+1:], true
			continue
		}
		if input[0] != '\\' {
			r.reject(errReplayFrame)
			return nil
		}
		input = input[1:]
		if len(r.frame) == 0 {
			if r.strict && len(input) != 0 {
				r.reject(errReplayTrailing)
				return nil
			}
			state := decodeReplay(r.payload, t.cols, t.rows)
			if state == nil {
				r.reject(errReplayState)
				return nil
			}
			t.installReplay(state)
			if r.done != nil {
				r.done(nil)
			}
			return input
		}
		if bytes.IndexAny(r.frame, "\r\n") >= 0 ||
			replayBase64.DecodedLen(len(r.frame)) > replayBytes-len(r.payload)+2 {
			r.reject(errReplayFrame)
			return nil
		}
		payload, err := replayBase64.AppendDecode(r.payload, r.frame)
		if err != nil || len(payload) > replayBytes {
			r.reject(errReplayFrame)
			return nil
		}
		r.payload = payload
		r.frame, r.prefix, r.sawESC = r.frame[:0], 0, false
	}
	return nil
}

func (r *replayReceiver) reject(err error) {
	done := r.done
	*r = replayReceiver{err: err}
	if done != nil {
		done(err)
	}
}

func (t *Terminal) installReplay(state *Terminal) {
	// Preserve the main Screen object and local host settings.
	state.reply, state.onEvent, state.clipboard = t.reply, t.onEvent, t.clipboard
	state.baseColors = t.baseColors
	state.widthPx, state.heightPx = t.widthPx, t.heightPx
	state.generation, state.layoutVersion = t.generation+1, t.layoutVersion+1
	state.dirty = t.dirty
	state.allDirty = true
	state.syncDirty = state.modes.SyncOutput
	if state.synchronized != nil {
		state.synchronized.Version = state.generation
		state.synchronized.LayoutVersion = state.layoutVersion
	}
	*t.primary = *state.primary
	state.primary = t.primary
	state.primary.styles.screen = t.primary
	state.s = state.primary
	if state.modes.AlternateScreen {
		state.s = state.alternate
	}
	*t = *state
	t.p.h = (*handler)(t)
}
