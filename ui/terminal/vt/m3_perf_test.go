package vt

import (
	"os"
	"runtime"
	"strings"
	"testing"
)

func BenchmarkTerminalM3ASCII100MB(b *testing.B) {
	p := []byte(strings.Repeat(strings.Repeat("x", 99)+"\n", 10000))
	v := New(Options{Cols: 120, Rows: 40})
	v.Write([]byte("\x1b[20h")) // process LF as the PTY's CRLF
	b.SetBytes(100 * int64(len(p)))
	b.ReportAllocs()
	for b.Loop() {
		for range 100 {
			v.Write(p)
		}
	}
}

func BenchmarkTerminalM3Sync(b *testing.B) {
	v := New(Options{Cols: 100, Rows: 30, Scrollback: 1000})
	payload := []byte("\x1b[?2026h" + strings.Repeat(strings.Repeat("a", 99)+"\r\n", 100) + "\x1b[?2026l")
	b.SetBytes(int64(len(payload)))
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		v.Write(payload)
		v.Snapshot()
	}
}

func BenchmarkTerminalM3Styled(b *testing.B) {
	v := New(Options{Cols: 100, Rows: 30, Scrollback: 1000})
	payload := []byte(strings.Repeat("\x1b[4:3;58:2::255:127:0mcolored underline\x1b[0m\r\n", 100))
	b.SetBytes(int64(len(payload)))
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		v.Write(payload)
	}
}

func TestM3ScrollbackHeap(t *testing.T) {
	if os.Getenv("TANGO_M3_HEAP") != "1" {
		t.Skip("explicit terminal heap measurement")
	}
	data := []byte(strings.Repeat(strings.Repeat("a", 199)+"\r\n", 100))
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	v := New(Options{Cols: 200, Rows: 30, Scrollback: 10000})
	for range 101 {
		v.Write(data)
	}
	v.Snapshot()
	runtime.GC()
	runtime.ReadMemStats(&after)
	runtime.KeepAlive(v)
	delta := int64(after.HeapAlloc) - int64(before.HeapAlloc)
	t.Logf("200 × 10000 retained history: %.2f MB heap increment", float64(delta)/1e6)
	if delta > 30_000_000 {
		t.Fatalf("heap increment %d exceeds 30 MB", delta)
	}
}
