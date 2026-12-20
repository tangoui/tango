package metal

import (
	"github.com/tangoui/tango/internal/render/gpu/internal/retainedtest"
	"testing"
)

func TestRetainedLayerDevice(t *testing.T) {
	retainedtest.RetainedLayers(t, func(t testing.TB) retainedtest.RetainedTestDevice { return newDevice(t) })
}

func TestRetainedLayerDamage(t *testing.T) {
	retainedtest.LayerDamage(t, newDevice(t))
}
