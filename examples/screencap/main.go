// The screencap example saves a PNG or sends packed BGRA frames to FFmpeg.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"log"
	"os"
	"os/exec"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/permission"
	"github.com/tangoui/tango/sys/screencap"
)

func main() {
	out := flag.String("out", "screen.png", "output path")
	display := flag.String("display", "", "display ID (empty for primary or Wayland picker)")
	region := flag.String("region", "", "x,y,width,height in display-local logical pixels")
	duration := flag.Duration("record", 0, "capture duration (MP4 with FFmpeg)")
	probe := flag.Duration("probe", 0, "measure frame delivery without writing pixels")
	fps := flag.Int("fps", 30, "maximum frames per second")
	cursor := flag.Bool("cursor", false, "include the system pointer")
	exclude := flag.Bool("exclude-own", false, "exclude this app's windows")
	request := flag.Bool("request", false, "request screen recording permission if needed")
	flag.Parse()

	opts := screencap.Options{DisplayID: *display, MaxFPS: *fps, IncludeCursor: *cursor, ExcludeOwnWindows: *exclude}
	if *region != "" {
		var x, y, w, h int
		if _, err := fmt.Sscanf(*region, "%d,%d,%d,%d", &x, &y, &w, &h); err != nil || w <= 0 || h <= 0 {
			log.Fatal("region must be x,y,width,height with positive dimensions")
		}
		opts.Region = image.Rectangle{Min: image.Pt(x, y), Max: image.Pt(x+w, y+h)}
	}
	if *fps <= 0 || *duration < 0 || *probe < 0 {
		log.Fatal("invalid rate or duration")
	}

	app := tango.New(tango.Options{Name: "Tango screen capture", ID: "io.tangoui.screencap", StartAccessory: true})
	result := make(chan error, 1)
	app.OnReady(func() {
		go func() {
			result <- run(app, opts, *out, *duration, *probe, *request)
			app.Quit()
		}()
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
	if err := <-result; err != nil {
		log.Fatal(err)
	}
}

func run(app *tango.App, opts screencap.Options, out string, duration, probe time.Duration, request bool) error {
	if request {
		status, err := permission.Check(app, permission.ScreenRecording)
		if err != nil {
			return err
		}
		if status != permission.Granted {
			status, err = permission.Request(app, permission.ScreenRecording)
			if err != nil {
				return err
			}
			if status != permission.Granted {
				return screencap.ErrPermissionDenied
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second+max(probe, duration))
	defer cancel()
	switch {
	case probe > 0:
		return measure(ctx, app, opts, probe)
	case duration > 0:
		return record(ctx, app, opts, out, duration)
	default:
		frame, err := screencap.Snapshot(ctx, app, opts)
		if err != nil {
			return err
		}
		fmt.Printf("%dx%d scale=%g\n", frame.Width, frame.Height, frame.Scale)
		return savePNG(frame, out)
	}
}

func savePNG(f screencap.Frame, out string) error {
	img := image.NewNRGBA(image.Rect(0, 0, f.Width, f.Height))
	for y := range f.Height {
		for x := range f.Width {
			i, j := y*f.Stride+x*4, y*img.Stride+x*4
			img.Pix[j], img.Pix[j+1], img.Pix[j+2], img.Pix[j+3] = f.BGRA[i+2], f.BGRA[i+1], f.BGRA[i], f.BGRA[i+3]
		}
	}
	file, err := os.Create(out)
	if err != nil {
		return err
	}
	return errors.Join(png.Encode(file, img), file.Close())
}

func measure(ctx context.Context, app *tango.App, opts screencap.Options, duration time.Duration) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var timer *time.Timer
	var first, last time.Time
	var frames, width, height int
	var scale float64
	err := screencap.Record(ctx, app, opts, func(f screencap.Frame) error {
		if frames == 0 {
			first, width, height, scale = f.Timestamp, f.Width, f.Height, f.Scale
			timer = time.AfterFunc(duration, cancel)
		}
		last = f.Timestamp
		frames++
		return nil
	})
	if timer != nil {
		timer.Stop()
	}
	if !errors.Is(err, context.Canceled) || frames < 2 {
		return fmt.Errorf("capture probe received %d frames: %w", frames, err)
	}
	elapsed := last.Sub(first)
	fmt.Printf("%dx%d scale=%g frames=%d interval_avg=%s fps=%.2f\n", width, height, scale, frames,
		elapsed/time.Duration(frames-1), float64(frames-1)/elapsed.Seconds())
	return nil
}

func record(ctx context.Context, app *tango.App, opts screencap.Options, out string, duration time.Duration) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var cmd *exec.Cmd
	var input io.WriteCloser
	var timer *time.Timer
	err := screencap.Record(ctx, app, opts, func(f screencap.Frame) error {
		if cmd == nil {
			cmd = exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error",
				"-f", "rawvideo", "-pix_fmt", "bgra", "-video_size", fmt.Sprintf("%dx%d", f.Width, f.Height),
				"-framerate", fmt.Sprint(opts.MaxFPS), "-i", "-", "-c:v", "libx264", "-vf",
				"pad=ceil(iw/2)*2:ceil(ih/2)*2", "-pix_fmt", "yuv420p", "-y", out)
			cmd.Stderr = os.Stderr
			var err error
			input, err = cmd.StdinPipe()
			if err != nil {
				return err
			}
			if err := cmd.Start(); err != nil {
				input.Close()
				input = nil
				return err
			}
			timer = time.AfterFunc(duration, cancel)
		}
		_, err := input.Write(f.BGRA)
		return err
	})
	if input != nil {
		timer.Stop()
		input.Close()
		if errors.Is(err, context.Canceled) {
			err = nil
		}
		return errors.Join(err, cmd.Wait())
	}
	return err
}
