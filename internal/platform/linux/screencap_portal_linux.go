//go:build linux && !android

package linux

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"image"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/tangoui/tango/internal/platform"
	"golang.org/x/sys/unix"
)

const (
	capPortalBus     = "org.freedesktop.portal.Desktop"
	capPortalPath    = "/org/freedesktop/portal/desktop"
	capPortalCast    = "org.freedesktop.portal.ScreenCast"
	capPortalRequest = "org.freedesktop.portal.Request"
	capPortalSession = "org.freedesktop.portal.Session"
)

type castStream struct {
	Node       uint32
	Properties map[string]dbus.Variant
}

type portalCaptureSession struct {
	conn    *dbus.Conn
	signals chan *dbus.Signal
	path    dbus.ObjectPath
	stream  castStream
	cursor  bool
	token   string
}

// Owns a portal session approved by permission.Request until the first
// capture consumes it. Restore tokens are scoped to this running app.
type portalCaptureState struct {
	mu            sync.Mutex
	closed        bool
	approval      *portalCaptureSession
	token         string
	requestCancel context.CancelFunc
}

func (p *portalCaptureState) close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	if p.requestCancel != nil {
		p.requestCancel()
	}
	if p.approval != nil {
		p.approval.close()
		p.approval = nil
	}
}

func captureOnX11() bool {
	if err := loadSystemLibs(); err != nil || !gdkX11Available {
		return false
	}
	display := gdkDisplayGetDefault()
	return display != 0 && gTypeCheckInstanceIsA(display, gdkX11DisplayGetType())
}

func (*backend) captureXPermission() (platform.PermissionStatus, error) {
	if err := bindXCapture(); err != nil {
		return platform.StatusNotDetermined, err
	}
	display := gdkX11DisplayGetXDisplay(gdkDisplayGetDefault())
	if display == 0 || xCapture.shmQuery(display) == 0 {
		return platform.StatusNotDetermined, platform.ErrUnsupported
	}
	return platform.StatusGranted, nil
}

func (b *backend) CheckPermission(p platform.Permission, done func(platform.PermissionStatus, error)) {
	if p != platform.PermScreenRecording {
		done(platform.StatusNotDetermined, platform.ErrUnsupported)
		return
	}
	if captureOnX11() {
		status, err := b.captureXPermission()
		done(status, err)
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		conn, err := dbus.ConnectSessionBus(dbus.WithContext(ctx))
		if err != nil {
			done(platform.StatusNotDetermined, portalBusError(err))
			return
		}
		defer conn.Close()
		if _, _, err = portalCapabilities(ctx, conn); err != nil {
			done(platform.StatusNotDetermined, err)
			return
		}
		b.capturePortal.mu.Lock()
		approved := b.capturePortal.approval
		if approved != nil && approved.ended() {
			approved.close()
			b.capturePortal.approval = nil
			approved = nil
		}
		granted := approved != nil || b.capturePortal.token != ""
		b.capturePortal.mu.Unlock()
		if granted {
			done(platform.StatusGranted, nil)
		} else {
			done(platform.StatusNotDetermined, nil)
		}
	}()
}

func (b *backend) RequestPermission(p platform.Permission, done func(platform.PermissionStatus, error)) {
	if p != platform.PermScreenRecording || captureOnX11() {
		b.CheckPermission(p, done)
		return
	}
	go b.capturePortal.request(done)
}

func (p *portalCaptureState) request(done func(platform.PermissionStatus, error)) {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		done(platform.StatusNotDetermined, context.Canceled)
		return
	}
	if p.approval != nil && p.approval.ended() {
		p.approval.close()
		p.approval = nil
	}
	if p.approval != nil || p.token != "" {
		p.mu.Unlock()
		done(platform.StatusGranted, nil)
		return
	}
	if p.requestCancel != nil {
		p.mu.Unlock()
		done(platform.StatusNotDetermined, platform.ErrNotAvailable)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.requestCancel = cancel
	p.mu.Unlock()
	defer cancel()
	session, err := openPortalCapture(ctx, false, "", true)
	p.mu.Lock()
	p.requestCancel = nil
	if session != nil {
		if p.closed {
			session.close()
			err = context.Canceled
		} else {
			p.approval = session
		}
	}
	p.mu.Unlock()
	switch {
	case err == nil:
		done(platform.StatusGranted, nil)
	case errors.Is(err, platform.ErrPermissionDenied):
		done(platform.StatusDenied, nil)
	default:
		done(platform.StatusNotDetermined, err)
	}
}

func (b *backend) PrepareScreenCapture(o platform.ScreenCaptureOptions) (platform.ScreenCapture, error) {
	if o.ExcludeOwn {
		return nil, fmt.Errorf("%w: Linux desktop window exclusion", platform.ErrUnsupported)
	}
	if captureOnX11() {
		return b.prepareXCapture(o)
	}
	if err := bindPipeWire(); err != nil {
		return nil, err
	}
	var position image.Point
	var logicalWidth int
	monitors := b.Displays()
	if o.DisplayID != "" {
		display, err := platform.CaptureDisplay(monitors, o.DisplayID)
		if err != nil {
			return nil, err
		}
		primary, err := platform.CaptureDisplay(monitors, "")
		if err != nil {
			return nil, err
		}
		// Match portal coordinates against GDK's original coordinates.
		var geo gdkRectangle
		gdk := ix.displayGetDefault()
		monitor := ix.displayGetPrimaryMonitor(gdk)
		if monitor == 0 {
			monitor = ix.displayGetMonitor(gdk, 0)
		}
		if monitor == 0 {
			return nil, platform.ErrDisplayChanged
		}
		ix.monitorGetGeometry(monitor, &geo)
		position = image.Pt(display.Bounds.X-primary.Bounds.X+int(geo.X), display.Bounds.Y-primary.Bounds.Y+int(geo.Y))
		logicalWidth = display.Bounds.Width
	}
	generation := b.captureGeneration.Load()
	fallbackLogicalWidth := 0
	if len(monitors) == 1 {
		fallbackLogicalWidth = monitors[0].Bounds.Width
	}
	return func(ctx context.Context, emit func(platform.ScreenFrame) error) error {
		session, err := b.capturePortal.take(ctx, o.IncludeCursor)
		if err != nil {
			return err
		}
		defer session.close()
		if o.DisplayID != "" && len(monitors) > 1 {
			p, ok := portalPair(session.stream.Properties["position"])
			if !ok || p != position {
				return fmt.Errorf("%w: select the requested monitor in the portal picker", platform.ErrDisplayChanged)
			}
		}
		if size, ok := portalPair(session.stream.Properties["size"]); ok && size.X > 0 {
			logicalWidth = size.X
		}
		if logicalWidth == 0 {
			logicalWidth = fallbackLogicalWidth
		}
		fd, err := session.remote(ctx)
		if err != nil {
			return err
		}
		return runPipeWire(ctx, fd, session.stream.Node, logicalWidth, o.Interval, func() bool {
			return generation == b.captureGeneration.Load() && !session.ended()
		}, emit)
	}, nil
}

func (p *portalCaptureState) take(ctx context.Context, cursor bool) (*portalCaptureSession, error) {
	p.mu.Lock()
	session := p.approval
	p.approval = nil
	token := p.token
	p.token = ""
	p.mu.Unlock()
	if session != nil {
		if session.cursor == cursor && !session.ended() {
			p.remember(session.token)
			return session, nil
		}
		token = session.token
		session.close()
	}
	session, err := openPortalCapture(ctx, cursor, token, false)
	if err == nil {
		p.remember(session.token)
	}
	return session, err
}

func (p *portalCaptureState) remember(token string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.closed && token != "" {
		p.token = token
	}
}

func portalPair(v dbus.Variant) (image.Point, bool) {
	pair, ok := v.Value().([]any)
	if !ok || len(pair) != 2 {
		return image.Point{}, false
	}
	x, okX := pair[0].(int32)
	y, okY := pair[1].(int32)
	return image.Pt(int(x), int(y)), okX && okY
}

func openPortalCapture(ctx context.Context, cursor bool, restore string, anyCursor bool) (_ *portalCaptureSession, err error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, fmt.Errorf("%w: ScreenCast session bus: %v", platform.ErrUnsupported, err)
	}
	s := &portalCaptureSession{conn: conn, signals: make(chan *dbus.Signal, 16), cursor: cursor}
	defer func() {
		if err != nil {
			s.close()
		}
	}()
	if !conn.SupportsUnixFDs() {
		return nil, platform.ErrUnsupported
	}
	version, modes, err := portalCapabilities(ctx, conn)
	if err != nil {
		return nil, err
	}
	mode := uint32(1) // hidden
	if cursor || (anyCursor && modes&mode == 0) {
		s.cursor, mode = true, 2 // embedded
	}
	if modes&mode == 0 {
		return nil, fmt.Errorf("%w: portal lacks requested cursor mode", platform.ErrUnsupported)
	}
	conn.Signal(s.signals)
	for _, match := range [][]dbus.MatchOption{
		{dbus.WithMatchSender(capPortalBus), dbus.WithMatchInterface(capPortalRequest), dbus.WithMatchMember("Response")},
		{dbus.WithMatchSender(capPortalBus), dbus.WithMatchInterface(capPortalSession), dbus.WithMatchMember("Closed")},
	} {
		if err := conn.AddMatchSignalContext(ctx, match...); err != nil {
			return nil, portalBusError(err)
		}
	}
	result, err := s.request(ctx, "CreateSession", nil, map[string]dbus.Variant{
		"session_handle_token": dbus.MakeVariant(portalToken()),
	})
	if err != nil {
		return nil, err
	}
	// The original portal published this object path as a string.
	switch handle := result["session_handle"].Value().(type) {
	case string:
		s.path = dbus.ObjectPath(handle)
	case dbus.ObjectPath:
		s.path = handle
	}
	if !s.path.IsValid() {
		return nil, fmt.Errorf("ScreenCast portal returned an invalid session handle")
	}
	opts := map[string]dbus.Variant{"types": dbus.MakeVariant(uint32(1)), "cursor_mode": dbus.MakeVariant(mode)}
	if version >= 4 {
		opts["persist_mode"] = dbus.MakeVariant(uint32(1))
		if restore != "" {
			opts["restore_token"] = dbus.MakeVariant(restore)
		}
	}
	if _, err = s.request(ctx, "SelectSources", []any{s.path}, opts); err != nil {
		return nil, err
	}
	result, err = s.request(ctx, "Start", []any{s.path, ""}, nil)
	if err != nil {
		return nil, err
	}
	var streams []castStream
	raw, ok := result["streams"]
	if !ok || dbus.Store([]any{raw.Value()}, &streams) != nil || len(streams) != 1 {
		return nil, fmt.Errorf("ScreenCast portal returned no single monitor stream")
	}
	s.stream = streams[0]
	s.token, _ = result["restore_token"].Value().(string)
	return s, nil
}

func portalCapabilities(ctx context.Context, conn *dbus.Conn) (version, modes uint32, err error) {
	obj := conn.Object(capPortalBus, capPortalPath)
	get := func(name string) (uint32, error) {
		var variant dbus.Variant
		err := obj.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, capPortalCast, name).Store(&variant)
		v, _ := variant.Value().(uint32)
		return v, portalBusError(err)
	}
	types, err := get("AvailableSourceTypes")
	if err != nil {
		return 0, 0, err
	}
	if types&1 == 0 {
		return 0, 0, fmt.Errorf("%w: portal does not offer monitor capture", platform.ErrUnsupported)
	}
	version, err = get("version")
	if err != nil || version < 2 {
		return version, 1, err
	}
	modes, err = get("AvailableCursorModes")
	return version, modes, err
}

func portalToken() string {
	return "tango_" + rand.Text()
}

func (s *portalCaptureSession) request(ctx context.Context, method string, args []any, options map[string]dbus.Variant) (map[string]dbus.Variant, error) {
	if options == nil {
		options = make(map[string]dbus.Variant)
	}
	token := portalToken()
	options["handle_token"] = dbus.MakeVariant(token)
	unique := strings.ReplaceAll(strings.TrimPrefix(s.conn.Names()[0], ":"), ".", "_")
	path := dbus.ObjectPath(capPortalPath + "/request/" + unique + "/" + token)
	closeRequest := func() {
		s.conn.Object(capPortalBus, path).Call(capPortalRequest+".Close", dbus.FlagNoReplyExpected)
	}
	var actual dbus.ObjectPath
	obj := s.conn.Object(capPortalBus, capPortalPath)
	if err := obj.CallWithContext(ctx, capPortalCast+"."+method, 0, append(args, options)...).Store(&actual); err != nil {
		if ctx.Err() != nil {
			closeRequest()
		}
		return nil, portalBusError(err)
	}
	path = actual
	for {
		select {
		case signal, open := <-s.signals:
			if !open {
				return nil, platform.ErrNotAvailable
			}
			if signal.Path == s.path && signal.Name == capPortalSession+".Closed" {
				return nil, platform.ErrPermissionDenied
			}
			if signal.Path != path || signal.Name != capPortalRequest+".Response" {
				continue
			}
			var code uint32
			var result map[string]dbus.Variant
			if err := dbus.Store(signal.Body, &code, &result); err != nil {
				return nil, err
			}
			if code != 0 {
				return nil, portalResponseError(method, code)
			}
			return result, nil
		case <-ctx.Done():
			closeRequest()
			return nil, context.Cause(ctx)
		}
	}
}

func portalResponseError(method string, code uint32) error {
	if code == 1 {
		return fmt.Errorf("%w: ScreenCast picker canceled", platform.ErrPermissionDenied)
	}
	return fmt.Errorf("%w: ScreenCast %s returned response %d", platform.ErrNotAvailable, method, code)
}

func portalBusError(err error) error {
	if err == nil {
		return nil
	}
	var e dbus.Error
	if errors.As(err, &e) {
		switch e.Name {
		case "org.freedesktop.DBus.Error.ServiceUnknown", "org.freedesktop.DBus.Error.NameHasNoOwner",
			"org.freedesktop.DBus.Error.UnknownMethod", "org.freedesktop.DBus.Error.UnknownInterface",
			"org.freedesktop.DBus.Error.UnknownProperty", "org.freedesktop.DBus.Error.InvalidArgs",
			"org.freedesktop.portal.Error.NotImplemented":
			return fmt.Errorf("%w: ScreenCast portal: %v", platform.ErrUnsupported, err)
		case "org.freedesktop.DBus.Error.AccessDenied", "org.freedesktop.portal.Error.NotAllowed":
			return fmt.Errorf("%w: ScreenCast portal: %v", platform.ErrPermissionDenied, err)
		}
	}
	return err
}

func (s *portalCaptureSession) remote(ctx context.Context) (int, error) {
	var fd dbus.UnixFD
	obj := s.conn.Object(capPortalBus, capPortalPath)
	if err := obj.CallWithContext(ctx, capPortalCast+".OpenPipeWireRemote", 0, s.path, map[string]dbus.Variant{}).Store(&fd); err != nil {
		return -1, portalBusError(err)
	}
	unix.CloseOnExec(int(fd))
	return int(fd), nil
}

func (s *portalCaptureSession) ended() bool {
	for {
		select {
		case signal, ok := <-s.signals:
			if !ok || signal.Path == s.path && signal.Name == capPortalSession+".Closed" {
				return true
			}
		default:
			return false
		}
	}
}

func (s *portalCaptureSession) close() {
	if s.path.IsValid() {
		s.conn.Object(capPortalBus, s.path).Call(capPortalSession+".Close", dbus.FlagNoReplyExpected)
	}
	s.conn.Close()
}
