//go:build darwin && !ios

package darwin

import (
	"runtime"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/tangoui/tango/internal/platform"
)

func TestNowPlayingMediaPlayer(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	load()
	b := &backend{}
	var received platform.MediaCommand
	session, err := b.NewNowPlaying("test.player", "Test Player", platform.MediaPlay, func(c platform.MediaCommand) {
		received = c
	})
	if err != nil {
		t.Fatal(err)
	}
	s := session.(*nowPlayingSession)
	defer s.Close()
	if err := s.Update(platform.NowPlayingState{Title: "Example", Playback: 1, Position: 5 * time.Second, Rate: 1}); err != nil {
		t.Fatal(err)
	}
	withPool(func() {
		info := send(s.info, "nowPlayingInfo")
		title := send(info, "objectForKey:", uintptr(mediaPlayer.keys["MPMediaItemPropertyTitle"]))
		if got := goString(title); got != "Example" {
			t.Fatalf("title = %q", got)
		}
		if status := objc.Send[int](s.target, sel("tangoPlay:"), id(0)); status != 0 || received.Action != platform.MediaPlay {
			t.Fatalf("remote command = %+v, status = %d", received, status)
		}
	})
}
