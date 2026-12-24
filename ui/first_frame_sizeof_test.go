package ui

import (
	"testing"
	"unsafe"

	"github.com/tangoui/tango/ui/internal/flexbox"
)

// TestFirstFrameSizeof records the fixed portions of the first-frame data
// structures. The log is copied into the F report together with the runtime
// allocation probe. Keeping this as a test makes the table reproducible when
// node fields move between hot and cold storage.
func TestFirstFrameSizeof(t *testing.T) {
	t.Logf("sizeof node=%d nodeCold=%d flexbox.Node=%d rscope=%d fpNode=%d paintRecordSlot=%d paintRecordOffsets=%d", unsafe.Sizeof(node{}), unsafe.Sizeof(nodeCold{}), unsafe.Sizeof(flexbox.Node{}), unsafe.Sizeof(rscope{}), unsafe.Sizeof(fpNode{}), unsafe.Sizeof(paintRecordSlot{}), unsafe.Sizeof(paintRecordOffsets{}))
}
