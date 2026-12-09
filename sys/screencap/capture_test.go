package screencap

import (
	"context"
	"errors"
	"image"
	"testing"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/internal/platform"
	"github.com/tangoui/tango/internal/platform/fake"
	"github.com/tangoui/tango/internal/platform/fake/apphook"
	"github.com/tangoui/tango/internal/platform/fake/faketest"
)

func TestOptions(t *testing.T) {
	for _, opts := range []Options{
		{MaxFPS: -1},
		{MaxFPS: int(time.Second) + 1},
		{Region: image.Rect(1, 1, 1, 20)},
	} {
		if _, err := normalize(opts); !errors.Is(err, ErrInvalidOptions) {
			t.Errorf("normalize(%+v) = %v", opts, err)
		}
	}
	if got, err := normalize(Options{}); err != nil || got.Interval != time.Second/30 {
		t.Fatal(got, err)
	}
}

func TestCropAndReuse(t *testing.T) {
	pixels := make([]byte, 48)
	for i := range pixels {
		pixels[i] = byte(i)
	}
	src := platform.ScreenFrame{Pixels: pixels, Width: 4, Height: 2, Stride: 24, Scale: 2, Timestamp: time.Now()}
	var dst Frame
	if err := dst.copyFrom(src, image.Rect(1, 0, 5, 1)); err != nil {
		t.Fatal(err)
	}
	if dst.Width != 2 || dst.Height != 2 || dst.Stride != 8 || dst.Scale != 2 || dst.BGRA[0] != 8 || dst.BGRA[8] != 32 {
		t.Fatal(dst)
	}
	first := &dst.BGRA[0]
	if err := dst.copyFrom(src, image.Rect(1, 0, 5, 1)); err != nil || &dst.BGRA[0] != first {
		t.Fatal("crop buffer was replaced", err)
	}
	if err := dst.copyFrom(src, image.Rect(4, 0, 5, 1)); !errors.Is(err, ErrInvalidOptions) {
		t.Fatal(err)
	}
}

func TestRecordStopsAndReleases(t *testing.T) {
	b := &captureBackend{Backend: fake.New(), released: make(chan struct{})}
	a := apphook.NewApp(b, tango.Options{}).(*tango.App)
	faketest.Start(t, a, b.Backend)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var got Frame
	err := Record(ctx, a, Options{}, func(frame Frame) error {
		got = frame
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) || got.Width != 1 || !got.Timestamp.After(time.Time{}) {
		t.Fatal(got, err)
	}
	select {
	case <-b.released:
	default:
		t.Fatal("backend still running")
	}
}

func TestCaptureUnsupported(t *testing.T) {
	a, _ := faketest.RunMinimal(t, tango.Options{})
	if _, err := Snapshot(t.Context(), a, Options{}); !errors.Is(err, ErrUnsupported) {
		t.Fatal(err)
	}
}

type captureBackend struct {
	*fake.Backend
	released chan struct{}
}

func (b *captureBackend) PrepareScreenCapture(platform.ScreenCaptureOptions) (platform.ScreenCapture, error) {
	return func(ctx context.Context, emit func(platform.ScreenFrame) error) error {
		defer close(b.released)
		frame := platform.ScreenFrame{Pixels: []byte{1, 2, 3, 255}, Width: 1, Height: 1, Stride: 4, Scale: 1, Timestamp: time.Now()}
		if err := emit(frame); err != nil {
			return err
		}
		<-ctx.Done()
		return context.Cause(ctx)
	}, nil
}

func TestFormats(t *testing.T) {
	for _, tc := range []struct {
		format platform.ScreenPixelFormat
		pixels [4]byte
		alpha  byte
	}{
		{platform.ScreenBGRA, [4]byte{3, 2, 1, 4}, 4},
		{platform.ScreenRGBA, [4]byte{1, 2, 3, 4}, 4},
		{platform.ScreenBGRX, [4]byte{3, 2, 1, 0}, 255},
		{platform.ScreenRGBX, [4]byte{1, 2, 3, 0}, 255},
	} {
		var f Frame
		err := f.copyFrom(platform.ScreenFrame{Pixels: tc.pixels[:], Width: 1, Height: 1, Stride: 4, Scale: 1, Format: tc.format}, image.Rectangle{})
		want := [4]byte{3, 2, 1, tc.alpha}
		if err != nil || [4]byte(f.BGRA) != want {
			t.Errorf("format %d: got %v, %v, want %v", tc.format, f.BGRA, err, want)
		}
	}
}

func BenchmarkCopyFrame1080p(b *testing.B) {
	for _, tc := range []struct {
		name   string
		format platform.ScreenPixelFormat
	}{
		{"BGRA", platform.ScreenBGRA},
		{"BGRX", platform.ScreenBGRX},
	} {
		b.Run(tc.name, func(b *testing.B) {
			const width, height = 1920, 1080
			src := platform.ScreenFrame{
				Pixels: make([]byte, width*height*4), Width: width, Height: height,
				Stride: width * 4, Scale: 1, Format: tc.format,
			}
			dst := Frame{}
			if err := dst.copyFrom(src, image.Rectangle{}); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.SetBytes(width * height * 4)
			for b.Loop() {
				if err := dst.copyFrom(src, image.Rectangle{}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
