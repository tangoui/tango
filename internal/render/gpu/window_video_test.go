package gpu

import (
	"errors"
	"image"
	"testing"

	"github.com/tangoui/tango/ui/paint"
)

type countedVideoSession struct{ closed *int }

func (s countedVideoSession) Close() { *s.closed++ }

func TestWindowVideoSessionLifetime(t *testing.T) {
	var slot WindowVideoSlot
	var opened, drawn, closed, released int
	src := &paint.WindowVideoSource{Open: func(paint.WindowVideoContext) (paint.WindowVideoSession, error) {
		opened++
		return countedVideoSession{&closed}, nil
	}}
	frame := &paint.WindowVideoFrame{
		Source: src,
		Acquire: func() func() {
			return func() { released++ }
		},
		Draw: func(paint.WindowVideoSession, paint.WindowVideoTarget) error {
			drawn++
			return nil
		},
	}
	target := paint.WindowVideoTarget{Size: image.Pt(16, 16)}
	for _, gen := range []uint64{0, 0, 1} {
		if err := slot.Draw(frame, gen, paint.WindowVideoContext{}, target); err != nil {
			t.Fatal(err)
		}
	}
	target.Size.X *= 2
	if err := slot.Draw(frame, 1, paint.WindowVideoContext{}, target); err != nil {
		t.Fatal(err)
	}
	slot.Close()
	slot.Close()
	if opened != 2 || drawn != 3 || released != 3 || closed != 2 {
		t.Fatalf("opened=%d drawn=%d released=%d closed=%d", opened, drawn, released, closed)
	}
}

func TestWindowVideoSessionFailure(t *testing.T) {
	var slot WindowVideoSlot
	var closed, opened int
	failure := errors.New("draw failed")
	frame := &paint.WindowVideoFrame{
		Source: &paint.WindowVideoSource{Open: func(paint.WindowVideoContext) (paint.WindowVideoSession, error) {
			opened++
			return countedVideoSession{&closed}, nil
		}},
		Draw: func(paint.WindowVideoSession, paint.WindowVideoTarget) error { return failure },
	}
	target := paint.WindowVideoTarget{Size: image.Pt(8, 8)}
	for _, gen := range []uint64{1, 2} {
		if err := slot.Draw(frame, gen, paint.WindowVideoContext{}, target); !errors.Is(err, failure) {
			t.Fatal(err)
		}
	}
	if opened != 1 || closed != 1 {
		t.Fatalf("opened=%d closed=%d", opened, closed)
	}
}
