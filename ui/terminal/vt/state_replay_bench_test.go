package vt

import (
	"strings"
	"testing"
)

func benchmarkStateHistory(b *testing.B, content string) *Terminal {
	b.Helper()
	const cols, rows, history = 200, 30, 10000
	src := New(Options{Cols: cols, Rows: rows, Scrollback: history})
	var line string
	switch content {
	case "styled":
		line = "\x1b[32m" + strings.Repeat("x", 60) +
			"\x1b[38;2;67;123;226;4:3m" + strings.Repeat("y", 80) +
			"\x1b[58:5:44;4:2m" + strings.Repeat("z", 60) + "\x1b[0m"
	case "shell":
		line = "\x1b[32muser@host\x1b[0m ~/src $ git status --short"
	}
	src.Write([]byte(strings.Repeat(line+"\r\n", history+rows)))
	if src.Screen().ScrollbackLen() != history {
		b.Fatalf("got %d history rows, want %d", src.Screen().ScrollbackLen(), history)
	}
	return src
}

func BenchmarkStateReplayEncode(b *testing.B) {
	for _, content := range []string{"styled", "shell", "empty"} {
		b.Run(content, func(b *testing.B) {
			src := benchmarkStateHistory(b, content)
			for _, reuse := range []bool{true, false} {
				name := "cold"
				if reuse {
					name = "reuse"
				}
				b.Run(name, func(b *testing.B) {
					var dst []byte
					var wireLen int
					b.ReportAllocs()
					for b.Loop() {
						wire, err := src.AppendState(dst[:0], StateOptions{})
						if err != nil {
							b.Fatal(err)
						}
						wireLen = len(wire)
						if reuse {
							dst = wire
						}
					}
					b.ReportMetric(float64(wireLen), "wire-B/op")
				})
			}
		})
	}
}

func BenchmarkStateReplayWrite(b *testing.B) {
	for _, content := range []string{"styled", "shell", "empty"} {
		b.Run(content, func(b *testing.B) {
			src := benchmarkStateHistory(b, content)
			wire := stateStream(b, src, StateOptions{})
			b.ReportAllocs()
			for b.Loop() {
				b.StopTimer()
				var ok bool
				dst := NewReplayTarget(Options{Cols: src.cols, Rows: src.rows}, func(err error) { ok = err == nil })
				b.StartTimer()
				dst.Write(wire)
				if !ok || dst.Screen().ScrollbackLen() != src.Screen().ScrollbackLen() {
					b.Fatal("replay failed")
				}
			}
			b.ReportMetric(float64(len(wire)), "wire-B/op")
		})
	}
}
