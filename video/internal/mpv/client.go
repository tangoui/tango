// Package mpv adapts the libmpv client API to Go values.
package mpv

import "errors"

// Option is an mpv option. A file can supply multiple entries for append options.
type Option struct {
	Name, Value string
}

// Client owns one libmpv instance. Wait and Wakeup may run concurrently with
// commands. After waking and joining the event reader, the owner must call Close.
type Client interface {
	Load(source string, options []Option) (int64, error)
	Command(args ...string) error
	Property(name string) (any, error)
	Observe(name string) error
	Wait() Event
	Wakeup()
	Close()
}

var ErrPropertyUnavailable = errors.New("mpv: property unavailable")

type Kind uint8

const (
	None Kind = iota
	StartFile
	FileLoaded
	EndFile
	PropertyChanged
	Overflow
	Shutdown
	Seek
	PlaybackRestart
)

type EndReason uint8

const (
	EndOther EndReason = iota
	EndEOF
	EndError
	EndRedirect
)

type Event struct {
	Kind               Kind
	Property           string
	Entry, InsertEntry int64
	InsertCount        int32
	End                EndReason
	Err                error
}
