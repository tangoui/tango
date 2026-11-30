// Package notify shows system notifications (Notification Center on macOS,
// the notification area on Windows, the freedesktop notification service on
// Linux) and reports clicks on them.
//
//	if ok, err := notify.RequestPermission(a); ok && err == nil {
//		id, err := notify.Send(a, notify.Message{Title: "Build done", Body: "3 warnings"})
//		...
//	}
//	notify.OnClickWithData(a, func(id, data string) { openSession(data) })
//
// Set Message.Data to attach an application value. Store the returned id
// to withdraw the notification with RemoveDelivered when it is read.
//
// Functions are safe from any goroutine once the app runs. They return
// ErrUnsupported when the backend has no notifications and
// tango.ErrNotRunning after the app quit.
//
// Platform notes: on macOS notifications need the app to run from a .app
// bundle with a bundle identifier, and the user must allow them. A bare
// go run or go build executable returns an error. If
// RequestPermission returns "Notifications are not allowed for this
// application" when testing a bundle from a temporary directory, quit
// the app, move the signed bundle to /Applications or ~/Applications and
// relaunch it with Finder or open. Check the app in System Settings >
// Notifications if permission was already requested. See the [notify guide].
//
// Windows shows WinRT toast notifications. The app's ID (else Name) becomes the
// process's AppUserModelID and is registered under HKCU so an app without
// a Start-menu shortcut can show toasts; a click on a toast still in the
// Action Center calls OnClick while the app runs, but cannot launch a
// closed app (that needs a shortcut or package with the same AUMID and a
// COM activator). Where toasts are unavailable or turned off — or with
// TANGO_WINDOWS_TOAST=0 — they fall back to notification-area balloons.
// On Linux they go to
// org.freedesktop.Notifications over D-Bus. On iOS they are local
// UNUserNotificationCenter notifications, shown as banners also while the
// app is in the foreground; Send asks for permission the first time. On
// Android they go to a "Notifications" channel (a "Silent notifications"
// one for Silent); on Android 13+ the app must declare "notifications" in
// tan.json (POST_NOTIFICATIONS) and Send asks the first time. On both,
// a tap opens the app and calls OnClick; a tap on a notification of an
// earlier run (including the one that launched the app) arrives through
// OnClick too.
//
// [notify guide]: https://tangoui.github.io/tango/guide/system/notify#macos-通知排障
package notify

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/internal/corehook"
	"github.com/tangoui/tango/internal/platform"
)

// ErrUnsupported is platform.ErrUnsupported.
var ErrUnsupported = platform.ErrUnsupported

// MaxDataBytes is the maximum size of Message.Data in bytes.
const MaxDataBytes = 1024

// Message is the content of a notification.
type Message struct {
	Title    string
	Subtitle string // shown under the title on macOS; merged into the body elsewhere
	Body     string
	Silent   bool   // no sound
	Data     string // optional application data, at most MaxDataBytes bytes
}

// appState holds the click handlers of one App.
type appState struct {
	a        *tango.App
	mu       sync.Mutex
	handlers []func(id, data string)
	hooked   bool // listening for EventNotificationOpened
}

var (
	states sync.Map // *tango.App -> *appState
	seq    atomic.Uint64
	// prefix keeps ids unique across runs of the app, since macOS keeps
	// delivered notifications (and their ids) after the app quits.
	prefix = fmt.Sprintf("tango-%x", time.Now().UnixNano())
)

func state(a *tango.App) *appState {
	v, _ := states.LoadOrStore(a, &appState{a: a})
	return v.(*appState)
}

func notifier(a *tango.App) (platform.Notifier, error) {
	n, ok := a.Backend().(platform.Notifier)
	if !ok {
		return nil, ErrUnsupported
	}
	return n, nil
}

type permResult struct {
	granted bool
	err     error
}

// RequestPermission asks the user, if the platform requires it and they
// were not asked before, to allow notifications. It reports whether
// notifications may be shown. It blocks until the user answers; called on
// the main thread it keeps the event loop running meanwhile.
func RequestPermission(a *tango.App) (bool, error) {
	n, err := notifier(a)
	if err != nil {
		return false, err
	}
	r, err := tango.TryAwaitAsync(a, func(done func(permResult)) {
		n.RequestNotifyPermission(func(g bool, err error) { done(permResult{g, err}) })
	})
	if err != nil {
		return false, err
	}
	return r.granted, r.err
}

type sendResult struct {
	err error
	ran bool
}

// Send shows a notification and returns its id, which OnClick handlers
// receive when the user clicks it.
func Send(a *tango.App, m Message) (string, error) {
	if len(m.Data) > MaxDataBytes {
		return "", fmt.Errorf("notify: data exceeds %d bytes", MaxDataBytes)
	}
	n, err := notifier(a)
	if err != nil {
		return "", err
	}
	id := fmt.Sprintf("%s-%d", prefix, seq.Add(1))
	st := state(a)
	pn := platform.Notification{ID: id, Title: m.Title, Subtitle: m.Subtitle, Body: m.Body, Silent: m.Silent, Data: m.Data}
	r := tango.Await(a, func() sendResult {
		return sendResult{n.Notify(pn, func() { st.clicked(id, m.Data) }), true}
	})
	if !r.ran {
		return "", tango.ErrNotRunning
	}
	if r.err != nil {
		return "", r.err
	}
	return id, nil
}

// OnClick registers fn to run on the main thread when the user clicks a
// notification this app sent. On macOS, iOS and Android, this includes
// notifications sent by an earlier run, including the click that launched
// the app. Register before Run or in OnReady to receive the launch click.
// IDs stay unique across runs.
func OnClick(a *tango.App, fn func(id string)) {
	OnClickWithData(a, func(id, _ string) { fn(id) })
}

// OnClickWithData registers fn to receive a notification's id and Data on
// the main thread. Register before Run or in OnReady for launch clicks.
// macOS preserves Data across runs. On other platforms Data is available for
// clicks handled by the process that sent the notification. A notification
// sent without data delivers an empty string.
func OnClickWithData(a *tango.App, fn func(id, data string)) {
	st := state(a)
	st.mu.Lock()
	st.handlers = append(st.handlers, fn)
	hook := !st.hooked
	st.hooked = true
	st.mu.Unlock()
	if hook {
		a.OnEventKind(tango.EventNotificationOpened, func(ev tango.AppEvent) {
			st.clicked(ev.Notification, ev.NotificationData)
		})
	}
}

func (st *appState) clicked(id, data string) {
	st.mu.Lock()
	fns := slices.Clone(st.handlers)
	st.mu.Unlock()
	// Called by the backend's click callback directly (Send) or from an
	// app event: guard each handler on its own so a panic in one does not
	// skip the rest.
	for _, fn := range fns {
		corehook.Guard(st.a, "event handler", func() { fn(id, data) })
	}
}

// RemoveDelivered withdraws a delivered notification using its Send id.
// A missing notification is a no-op. An empty id returns an error.
func RemoveDelivered(a *tango.App, id string) error {
	if id == "" {
		return errors.New("notify: missing notification id")
	}
	return remove(a, func(r platform.NotificationRemover) error { return r.RemoveDeliveredNotification(id) })
}

// RemoveAllDelivered withdraws the application's delivered notifications.
// Some platforms can only withdraw notifications tracked by this process.
func RemoveAllDelivered(a *tango.App) error {
	return remove(a, platform.NotificationRemover.RemoveAllDeliveredNotifications)
}

func remove(a *tango.App, fn func(platform.NotificationRemover) error) error {
	remover, ok := a.Backend().(platform.NotificationRemover)
	if !ok {
		return ErrUnsupported
	}
	r := tango.Await(a, func() sendResult { return sendResult{fn(remover), true} })
	if !r.ran {
		return tango.ErrNotRunning
	}
	return r.err
}
