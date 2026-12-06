package gpu

import (
	"errors"
	"image"

	"github.com/tangoui/tango/ui/paint"
)

// WindowVideoDevice reports whether the renderer can accept native video
// callbacks, independently of its ability to paint the rest of a window.
type WindowVideoDevice interface {
	WindowVideoUnavailable() string
}

// WindowVideoError asks the renderer to retry using the source's CPU frame.
type WindowVideoError struct {
	Source *paint.WindowVideoSource
	Err    error
}

func (e *WindowVideoError) Error() string { return e.Err.Error() }

// WindowVideoSlot keeps a device-owned session and generation. The device
// calls these methods with its native context current or locked.
type WindowVideoSlot struct {
	size    image.Point
	gen     uint64
	drawn   bool
	session paint.WindowVideoSession
	failure error
}

func (s *WindowVideoSlot) Draw(frame *paint.WindowVideoFrame, gen uint64, ctx paint.WindowVideoContext, target paint.WindowVideoTarget) error {
	if s.size != target.Size {
		s.Close()
		s.size = target.Size
	}
	if s.failure != nil {
		return s.failure
	}
	if s.drawn && s.gen == gen {
		return nil
	}
	if s.session == nil {
		open := frame.Source.Open
		if open == nil || frame.Draw == nil {
			s.failure = errors.New("window video source has no renderer")
			return s.failure
		}
		s.session, s.failure = open(ctx)
		if s.failure != nil {
			s.closeSession()
			return s.failure
		}
		if s.session == nil {
			s.failure = errors.New("window video source returned no session")
			return s.failure
		}
	}
	if frame.Acquire != nil {
		if release := frame.Acquire(); release != nil {
			defer release()
		}
	}
	if frame.Draw == nil {
		s.failure = errors.New("window video frame has no draw callback")
	} else {
		s.failure = frame.Draw(s.session, target)
	}
	if s.failure != nil {
		s.closeSession()
		return s.failure
	}
	s.gen, s.drawn = gen, true
	return nil
}

func (s *WindowVideoSlot) closeSession() {
	if s.session != nil {
		s.session.Close()
		s.session = nil
	}
}

func (s *WindowVideoSlot) Close() {
	s.closeSession()
	*s = WindowVideoSlot{}
}
