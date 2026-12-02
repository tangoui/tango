// webview-reparent-spike exercises one embedded page across two native windows.
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/internal/corehook"
	"github.com/tangoui/tango/internal/platform"
	"github.com/tangoui/tango/ipc"
	"github.com/tangoui/tango/runtime-js/runtimejs"
)

//go:embed page.html
var page []byte

type pageState struct {
	ID          string `json:"id"`
	Text        string `json:"text"`
	EditorID    string `json:"editorId"`
	EditorDraft string `json:"editorDraft"`
	Focused     bool   `json:"focused"`
	Dark        bool   `json:"dark"`
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	drawURL, stopDraw, err := serveDrawFixture()
	if err != nil {
		return err
	}
	defer stopDraw()
	app := tango.New(tango.Options{Name: "Tango Reparent Spike", ID: "dev.tango.reparent.spike", Assets: http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if req.URL.Path == "/host" {
			_, _ = w.Write([]byte("<!doctype html><title>Native host window</title>"))
			return
		}
		if req.URL.Path == "/draw-host.js" {
			w.Header().Set("Content-Type", "text/javascript")
			_, _ = w.Write(drawHost)
			return
		}
		_, _ = w.Write(page)
	})})
	app.AddBridgeScript(runtimejs.Script)

	router := ipc.NewRouter()
	reports := make(chan pageState, 4)
	jobStarted, jobRelease := make(chan struct{}, 1), make(chan struct{})
	router.Handle("spike.job", func(ctx context.Context, _ json.RawMessage) (any, error) {
		jobStarted <- struct{}{}
		select {
		case <-jobRelease:
			return "bridge resumed", nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
	router.Handle("spike.report", func(_ context.Context, args json.RawMessage) (any, error) {
		var states [1]pageState
		if err := json.Unmarshal(args, &states); err != nil {
			return nil, err
		}
		reports <- states[0]
		return nil, nil
	})
	app.OnMessage(func(s *tango.Surface, message string) {
		if !router.HandleMessage(s, message) {
			log.Print(message)
		}
	})
	result := make(chan error, 1)
	app.OnReady(func() {
		go func() {
			defer app.Quit()
			result <- exercise(app, reports, jobStarted, jobRelease, drawURL)
		}()
	})
	if err := app.Run(); err != nil {
		return err
	}
	select {
	case err := <-result:
		return err
	default:
		return errors.New("app quit before the probe finished")
	}
}

func exercise(app *tango.App, reports <-chan pageState, started <-chan struct{}, release chan<- struct{}, drawURL string) error {
	var first, second, web *tango.Surface
	var view platform.EmbeddedWebView
	var native uintptr
	window := func(title string) (*tango.Surface, error) {
		return app.NewSurface(tango.SurfaceOptions{Title: title, URL: "/host", Width: 520, Height: 360})
	}
	if err := tango.Await(app, func() error {
		var err error
		first, err = window("WebView source")
		if err != nil {
			return err
		}
		second, err = window("WebView destination")
		if err != nil {
			return err
		}
		s, embedded, err := corehook.NewEmbeddedWebView(first, nil, tango.SurfaceOptions{URL: "/?draw=" + url.QueryEscape(drawURL)}, "")
		if err != nil {
			return err
		}
		web, view = s.(*tango.Surface), embedded
		keepRenderingWhenCovered(view.Native())
		web.OnLoaded(func() {
			web.Eval(`window.__tango.post(JSON.stringify({loaded:location.pathname, runtime:typeof window.tango, probe:typeof window.spikeAfterMove}))`)
		})
		rect := platform.RectF{W: 520, H: 360}
		corehook.CommitWebPlacement(web, view, platform.WebPlacement{Frame: rect, Clip: rect})
		return nil
	}); err != nil {
		return err
	}
	next := func() (pageState, error) {
		select {
		case state := <-reports:
			return state, nil
		case <-time.After(35 * time.Second):
			return pageState{}, errors.New("no page report")
		}
	}
	before, err := next()
	if err != nil {
		return fmt.Errorf("initial document: %w", err)
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		return errors.New("bridge job did not start")
	}
	move := func(target *tango.Surface) error {
		return tango.Await(app, func() error {
			if native == 0 {
				native = view.Native()
			}
			if native == 0 {
				return errors.New("native WebView is unavailable")
			}
			view.FocusWeb()
			if err := web.ReparentWebView(target); err != nil {
				return err
			}
			if corehook.EmbeddedParent(web) != target || view.Native() != native {
				return errors.New("parent or native identity differs after move")
			}
			return nil
		})
	}
	if err := move(second); err != nil {
		return err
	}
	close(release)
	web.Eval(`window.spikeAfterMove()`)
	after, err := next()
	if err != nil {
		return fmt.Errorf("first move: %w", err)
	}
	expectedEditorDraft := "unsaved iframe editor"
	if drawURL != "" {
		expectedEditorDraft = "unsaved Draw label"
	}
	if before.ID == "" || before.EditorID == "" || after.ID != before.ID || after.EditorID != before.EditorID ||
		before.Text != "unsaved page input" || after.Text != before.Text ||
		before.EditorDraft != expectedEditorDraft || after.EditorDraft != before.EditorDraft || !after.Focused {
		return fmt.Errorf("page state or focus changed: before=%+v after=%+v", before, after)
	}
	fmt.Println("PASS same native WebView, document and sandboxed iframe, unsaved input, active input and pending IPC")
	if err := tango.Await(app, func() error { return probeNative(view.Native()) }); err != nil {
		return err
	}
	web.Eval(`window.spikeNativeReport()`)
	nativeState, err := next()
	if err != nil {
		return fmt.Errorf("native focus, input and theme: %w", err)
	}
	if err := verifyNative(nativeState); err != nil {
		return err
	}
	if err := move(first); err != nil {
		return err
	}
	closed := make(chan struct{})
	second.OnClosed(func() { close(closed) })
	second.Close()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		return errors.New("the former parent did not close")
	}
	web.Eval(`window.spikeAfterMove()`)
	back, err := next()
	if err != nil {
		return fmt.Errorf("return after closing the former parent: %w", err)
	}
	if back.ID != before.ID || back.EditorID != before.EditorID || back.EditorDraft != before.EditorDraft ||
		back.Text != nativeState.Text || !back.Focused {
		return fmt.Errorf("page state changed on return: %+v", back)
	}
	fmt.Println("PASS round trip and close of former parent")
	if drawURL != "" {
		fmt.Println("PASS packaged Draw custom editor retained the unsaved graph, dirty flag and document port")
	}
	return nil
}
