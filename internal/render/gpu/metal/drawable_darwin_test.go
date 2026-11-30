//go:build darwin && !ios

package metal

import (
	"image"
	"testing"
	"time"

	"github.com/tangoui/tango/internal/render/gpu/internal/gputest"
)

// A hosted present must return while CAMetalLayer is waiting. When the
// drawable arrives it must request a frame even if the UI has become idle.
func TestHostedMetalPresentDoesNotWaitForDrawable(t *testing.T) {
	size := devicePixels(gputest.SceneSize, 1)
	p := startPresenter(t, newTestLayer(t, image.Pt(20, 20)))
	source, ok := p.r.(interface{ SetDrawableWake(func()) })
	if !ok {
		t.Fatal("Metal renderer does not support hosted drawable wake-ups")
	}
	wake := make(chan struct{}, 1)
	source.SetDrawableWake(func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	})
	acquiring := make(chan struct{})
	proceed := make(chan struct{})
	finished := make(chan struct{})
	allow := time.AfterFunc(2*time.Second, func() { close(proceed) })
	t.Cleanup(func() {
		if allow.Stop() {
			close(proceed)
		}
	})
	next := p.nextDrawable
	p.nextDrawable = func(layer id) id {
		close(acquiring)
		<-proceed
		defer close(finished)
		return next(layer)
	}
	if err := p.r.Render(solidAndText(t), gputest.SceneSize, 1); err != nil {
		t.Fatal(err)
	}
	if err := p.present(size, 1); err != nil {
		t.Fatal(err)
	}
	select {
	case <-finished:
		t.Fatal("present waited for drawable acquisition")
	default:
	}
	select {
	case <-acquiring:
	case <-time.After(2 * time.Second):
		t.Fatal("did not start acquiring a drawable")
	}
	if allow.Stop() {
		close(proceed)
	}
	select {
	case <-wake:
	case <-time.After(2 * time.Second):
		t.Fatal("drawable did not wake the idle host")
	}
	p.nextDrawable = next
	if err := p.present(size, 1); err != nil {
		t.Fatal(err)
	}
	if p.presented != 1 {
		t.Fatalf("submitted drawables = %d, want 1", p.presented)
	}
}

func TestHostedMetalCloseWhileAcquiringDrawable(t *testing.T) {
	p := startPresenter(t, newTestLayer(t, image.Pt(20, 20)))
	acquiring := make(chan struct{})
	proceed := make(chan struct{})
	woke := make(chan struct{}, 1)
	p.r.(interface{ SetDrawableWake(func()) }).SetDrawableWake(func() { woke <- struct{}{} })
	p.nextDrawable = func(id) id {
		close(acquiring)
		<-proceed
		return 0
	}
	limit := time.AfterFunc(2*time.Second, func() { close(proceed) })
	t.Cleanup(func() {
		if limit.Stop() {
			close(proceed)
		}
	})
	if err := p.r.Render(solidAndText(t), gputest.SceneSize, 1); err != nil {
		t.Fatal(err)
	}
	if err := p.present(devicePixels(gputest.SceneSize, 1), 1); err != nil {
		t.Fatal(err)
	}
	select {
	case <-acquiring:
	case <-time.After(2 * time.Second):
		t.Fatal("did not start acquiring a drawable")
	}
	p.Close()
	if !limit.Stop() {
		t.Fatal("close waited for drawable acquisition")
	}
	close(proceed)
	deadline := time.Now().Add(2 * time.Second)
	for {
		p.drawables.mu.Lock()
		getting := p.drawables.getting
		p.drawables.mu.Unlock()
		if !getting {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("drawable worker did not finish after close")
		}
		time.Sleep(time.Millisecond)
	}
	select {
	case <-woke:
		t.Fatal("closed presenter requested a frame")
	default:
	}
}
