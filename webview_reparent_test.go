package tango

import (
	"errors"
	"testing"

	"github.com/tangoui/tango/internal/corehook"
	"github.com/tangoui/tango/internal/platform"
)

type directEmbedProxy struct {
	platform.Surface
	called bool
}

func (p *directEmbedProxy) NewProxyWebView(platform.SurfaceID, platform.SurfaceOptions, platform.WebOptions, corehook.ProxyWebViewEvents) (platform.EmbeddedWebView, error) {
	p.called = true
	return nil, errors.New("proxy creation attempted")
}

func TestDirectEmbedRejectsDevHostProxy(t *testing.T) {
	a, _ := newTestApp(t)
	proxy := &directEmbedProxy{}
	err := Await(a, func() error {
		parent := &Surface{app: a, ns: proxy}
		_, err := parent.EmbedWebView(SurfaceOptions{})
		return err
	})
	if !errors.Is(err, ErrUnsupported) || proxy.called {
		t.Fatalf("EmbedWebView error = %v, proxy attempted = %v", err, proxy.called)
	}
}

func TestReparentWebViewPreconditions(t *testing.T) {
	a, _ := newTestApp(t)
	Await(a, func() bool {
		parent := &Surface{app: a}
		child := &Surface{app: a}
		child.embedIn.Store(parent)
		closed := &Surface{app: a}
		closed.closed.Store(true)
		nested := &Surface{app: a}
		nested.embedIn.Store(parent)
		for _, tc := range []struct {
			name   string
			target *Surface
			want   error
		}{
			{"closed", closed, ErrSurfaceClosed},
			{"nested", nested, ErrUnsupported},
			{"same parent", parent, nil},
			{"other app", &Surface{app: &App{}}, ErrUnsupported},
		} {
			if err := child.ReparentWebView(tc.target); !errors.Is(err, tc.want) {
				t.Errorf("%s: got %v, want %v", tc.name, err, tc.want)
			}
			if child.embedIn.Load() != parent {
				t.Errorf("%s: owner changed", tc.name)
			}
		}
		return true
	})
}
