package mpv

import (
	"math/rand/v2"
	"testing"
	"time"
)

func TestRendererFrameQueuePacing(t *testing.T) {
	for _, tc := range []struct {
		name string
		fps  int
	}{{"24fps", 24}, {"60fps", 60}} {
		t.Run(tc.name, func(t *testing.T) {
			var q frameQueue[int]
			clock := time.Unix(0, 0)
			rng := rand.New(rand.NewPCG(3, 17))
			renders := tc.fps * 120
			next := time.Duration(0)
			var shown uint64
			for i := 0; i <= 60*120+2; i++ {
				tick := time.Duration(i) * time.Second / 60
				for next <= tick && q.generation < uint64(renders) {
					q.push(int(q.generation)+1, clock.Add(next))
					jitter := time.Duration(rng.IntN(6001)-3000) * time.Microsecond
					next = time.Duration(q.generation)*time.Second/time.Duration(tc.fps) + jitter
				}
				f := q.take(clock.Add(tick), func(int) bool { return true })
				if f.seq < shown {
					t.Fatalf("generation regressed from %d to %d", shown, f.seq)
				}
				shown = f.seq
			}
			if shown != uint64(renders) || float64(q.evicted)/float64(renders) > 0.005 {
				t.Fatalf("last generation %d of %d, evicted %d", shown, renders, q.evicted)
			}
		})
	}
}

func TestRendererFrameQueueRequiresReadyAndDueReplacement(t *testing.T) {
	var q frameQueue[int]
	now := time.Unix(0, 0)
	q.push(1, now)
	due := now.Add(50 * time.Millisecond)
	q.push(2, due)
	ready := func(v int) bool { return v == 2 }
	if got := q.take(due.Add(-time.Nanosecond), ready).seq; got != 0 || q.evicted != 0 {
		t.Fatalf("early: showed %d, evicted %d", got, q.evicted)
	}
	if got := q.nextReady(now, ready); !got.Equal(due) {
		t.Fatalf("next deadline %v, want %v", got, due)
	}
	if got := q.take(due, ready).seq; got != 2 || q.evicted != 1 {
		t.Fatalf("due: showed %d, evicted %d", got, q.evicted)
	}
}

func TestRendererFrameQueueRetainsLateFence(t *testing.T) {
	start := time.Unix(0, 0)
	for _, delay := range []time.Duration{30 * time.Millisecond, 60 * time.Millisecond} {
		const step = time.Second / 60
		var q frameQueue[int]
		for tick := range 64 {
			now := start.Add(time.Duration(tick) * step)
			if tick < 60 && !q.push(tick+1, now) {
				t.Fatalf("queue full at tick %d with fence delay %v", tick, delay)
			}
			ready := func(value int) bool {
				return now.Sub(start.Add(time.Duration(value-1)*step)) >= delay
			}
			want := max(0, min(60, tick-int((delay+step-1)/step)+1))
			if got := q.take(now, ready).value; got != want || q.evicted != 0 {
				t.Fatalf("delay %v tick %d: showed %d, want %d, evicted %d", delay, tick, got, want, q.evicted)
			}
		}
	}
}

func TestRendererFrameQueueFullKeepsPending(t *testing.T) {
	var q frameQueue[int]
	now := time.Unix(0, 0)
	for i := range pendingFrameLimit {
		if !q.push(i+1, now) {
			t.Fatal("queue filled early")
		}
	}
	if q.push(pendingFrameLimit+1, now) || q.evicted != 0 {
		t.Fatal("full queue displaced a pending frame")
	}
	if got := q.take(now, func(int) bool { return true }).value; got != 1 {
		t.Fatalf("showed %d, want first pending frame", got)
	}
}
