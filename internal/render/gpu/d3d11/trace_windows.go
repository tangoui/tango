//go:build windows

package d3d11

import (
	"unsafe"

	"github.com/tangoui/tango/internal/render/gpu/wintrace"
)

// DXGI_FRAME_STATISTICS. LARGE_INTEGER fields are 8-byte aligned.
type dxgiFrameStatistics struct {
	presentCount, presentRefreshCount, syncRefreshCount uint32
	_                                                   uint32
	syncQPC, syncGPU                                    int64
}

func (p *presenter) tracePresent(start, end int64, hr uintptr) {
	var count uint32
	var stats dxgiFrameStatistics
	countHR := comCall(p.swap, swapGetLastPresentCount, uintptr(unsafe.Pointer(&count)))
	statsHR := comCall(p.swap, swapGetFrameStatistics, uintptr(unsafe.Pointer(&stats)))
	// SyncQPCTime describes SyncRefreshCount. Project it onto the trace
	// clock so the reader can estimate the vblank of PresentRefreshCount.
	var syncNS int64
	if uint32(statsHR) == 0 {
		syncNS = wintrace.CounterNS(stats.syncQPC)
	}
	wintrace.Log("dxgi swap=%#x frame=%d call=%d return=%d hr=%#x count=%d count_hr=%#x stats_hr=%#x seen=%d refresh=%d sync_refresh=%d sync_ns=%d sync_qpc=%d",
		p.swap, p.d.frameSeq, start, end, uint32(hr), count, uint32(countHR), uint32(statsHR), stats.presentCount,
		stats.presentRefreshCount, stats.syncRefreshCount, syncNS, stats.syncQPC)
}
