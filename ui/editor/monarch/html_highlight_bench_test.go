package monarch_test

import (
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/editor/buffer"
	"github.com/tangoui/tango/ui/editor/highlight"
	"github.com/tangoui/tango/ui/editor/monarch"
	"github.com/tangoui/tango/ui/editor/regex"
)

func BenchmarkHighlightHTML(b *testing.B) {
	lx, err := monarch.NewRegistry().Lexer("html")
	if err != nil {
		b.Fatal(err)
	}
	source := strings.Repeat(`<section class="card" data-key='x'>
  <p>hello &amp; world</p><!-- note -->
  <script>
    if (a > 1) { run(`+"`x${y}`"+`) }
  </script>
  <style>
    .a { color: red; }
  </style>
</section>
`, 200)
	snapshot := buffer.NewSnapshot(source)
	lines := snapshot.LineCount()
	_, _, timeouts := regex.Stats()
	_, _, degraded := monarch.Stats()
	b.ReportAllocs()
	b.SetBytes(int64(len(source)))
	b.ResetTimer()
	for range b.N {
		h := highlight.New(lx)
		if !h.Highlight(snapshot, lines, time.Hour) {
			b.Fatal("highlight did not finish")
		}
	}
	b.StopTimer()
	_, _, endTimeouts := regex.Stats()
	_, _, endDegraded := monarch.Stats()
	b.ReportMetric(float64(endTimeouts-timeouts)/float64(b.N), "timeouts/op")
	b.ReportMetric(float64(endDegraded-degraded)/float64(b.N), "degraded/op")
}
