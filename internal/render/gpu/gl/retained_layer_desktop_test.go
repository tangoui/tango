//go:build linux || darwin

package gl

import (
	"github.com/tangoui/tango/internal/render/gpu/internal/retainedtest"
	"testing"
)

func TestRetainedLayerDevice(t *testing.T) {
	retainedtest.RetainedLayers(t, func(t testing.TB) retainedtest.RetainedTestDevice { return newTestDevice(t) })
}

func TestRetainedLayerDamage(t *testing.T) {
	retainedtest.LayerDamage(t, newTestDevice(t))
}
