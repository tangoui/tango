package flexbox

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unsafe"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
)

// Keep the edited block at 100 rows while increasing the number of
// independent blocks. A scroll viewport keeps changes within that block.
type layoutFixture struct {
	root, block, row, leaf, extra *Node
	textWidth                     *float32
	measures                      int64
}

func newLayoutFixture(nodes int) *layoutFixture {
	f := &layoutFixture{root: &Node{}}
	makeRow := func() *Node {
		width := float32(40)
		leaf := &Node{Measure: func(w, h float32) geom.Size {
			f.measures++
			return geom.Size{W: min(width, w), H: 16}
		}}
		if f.textWidth == nil {
			f.textWidth = &width
		}
		return &Node{Style: Style{Dir: layout.Row, Height: 20}, Children: []*Node{leaf}}
	}
	for i := 0; i < max(1, (nodes-1)/201); i++ {
		block := &Node{Style: Style{Height: 2000, ScrollY: true}}
		for j := 0; j < 100; j++ {
			block.Children = append(block.Children, makeRow())
		}
		f.root.Children = append(f.root.Children, block)
	}
	f.block = f.root.Children[0]
	f.row = f.block.Children[0]
	f.leaf = f.row.Children[0]
	f.extra = makeRow()
	return f
}

func BenchmarkFullSolve(b *testing.B) {
	for _, nodes := range []int{1000, 10000, 100000} {
		b.Run(fmt.Sprint(nodes), func(b *testing.B) {
			f := newLayoutFixture(nodes)
			Solve(f.root, 640, 480)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				Solve(f.root, 640, 480)
			}
		})
	}
}

func benchmarkEdit(f *layoutFixture, op string, i int) {
	w := float32(640)
	switch op {
	case "EditText":
		*f.textWidth = 40 + float32(i%2)
		f.leaf.MarkDirty()
	case "EditRowHeight":
		s := f.row.Style
		s.Height = 20 + float32(i%2)
		f.row.SetStyle(s)
	case "InsertRow":
		old := f.block.Children
		kids := make([]*Node, 0, 101)
		kids = append(kids, old[:50]...)
		if len(old) == 100 {
			kids = append(kids, f.extra)
			kids = append(kids, old[50:]...)
		} else {
			kids = append(kids, old[51:]...)
		}
		f.block.SetChildren(kids)
	case "ResizeWidth":
		w += float32(i % 2)
	}
	SolveIncremental(f.root, w, 480)
}

func BenchmarkIncremental(b *testing.B) {
	for _, op := range []string{"EditText", "EditRowHeight", "InsertRow", "ResizeWidth"} {
		for _, nodes := range []int{1000, 10000, 100000} {
			b.Run(fmt.Sprintf("%s/%d", op, nodes), func(b *testing.B) {
				f := newLayoutFixture(nodes)
				Solve(f.root, 640, 480)
				// Count on separate steps to keep instrumentation out of timing.
				before := f.measures
				var flexes int
				flexTestHook = func(*Node, bool) { flexes++ }
				benchmarkEdit(f, op, 1)
				count := 1
				if op != "InsertRow" {
					benchmarkEdit(f, op, 2)
					count++
				}
				flexTestHook = nil
				measures := float64(f.measures-before) / float64(count)
				if op == "InsertRow" {
					benchmarkEdit(f, op, 2) // restore the 100-row fixture
				}
				b.ReportAllocs()
				b.ResetTimer()
				runBenchmarkEdits(b, f, op)
				b.StopTimer()
				b.ReportMetric(float64(flexes)/float64(count), "flex/op")
				b.ReportMetric(measures, "measure/op")
			})
		}
	}
}

// Time insertion itself. Remove the extra row and settle that removal
// outside the timed interval so all measured insertions start at 100 rows.
func runBenchmarkEdits(b *testing.B, f *layoutFixture, op string) {
	for i := 0; i < b.N; i++ {
		benchmarkEdit(f, op, i+1)
		if op == "InsertRow" {
			b.StopTimer()
			benchmarkEdit(f, op, i+1)
			b.StartTimer()
		}
	}
}

func loadAverage() (float64, error) {
	out, err := exec.Command("sysctl", "-n", "vm.loadavg").Output()
	if err != nil {
		return 0, err
	}
	fields := strings.Fields(string(out))
	if len(fields) < 2 {
		return 0, fmt.Errorf("unexpected vm.loadavg: %s", out)
	}
	return strconv.ParseFloat(fields[1], 64)
}

func TestIncrementalScalesFlat(t *testing.T) {
	if os.Getenv("TANGO_FLEXBOX_TIMING") != "1" {
		t.Skip("set TANGO_FLEXBOX_TIMING=1 to run the isolated timing test")
	}
	load, err := loadAverage()
	if err != nil || load > 4 {
		t.Skipf("load gate: %v, %v", load, err)
	}
	for _, op := range []string{"EditText", "EditRowHeight", "InsertRow"} {
		var low, high float64 = math.Inf(1), 0
		for _, nodes := range []int{1000, 10000, 100000} {
			var samples [5]int64
			for i := range samples {
				before, err := loadAverage()
				if err != nil || before > 4 {
					t.Skipf("load gate before sample: %v, %v", before, err)
				}
				result := testing.Benchmark(func(b *testing.B) {
					f := newLayoutFixture(nodes)
					Solve(f.root, 640, 480)
					b.ResetTimer()
					runBenchmarkEdits(b, f, op)
				})
				after, err := loadAverage()
				if err != nil || after > 4 {
					t.Skipf("load gate after sample: %v, %v", after, err)
				}
				samples[i] = result.NsPerOp()
			}
			slices.Sort(samples[:])
			median := float64(samples[2])
			t.Logf("%s %d: %v ns/op", op, nodes, samples)
			low, high = min(low, median), max(high, median)
		}
		if high/low > 2 {
			t.Errorf("%s scaling %.3fx > 2", op, high/low)
		}
	}
}

func TestLayoutMemory(t *testing.T) {
	f := newLayoutFixture(100000)
	Solve(f.root, 640, 480)
	logLayoutMemory(t, "first frame", f.root)
	benchmarkEdit(f, "EditText", 1)
	benchmarkEdit(f, "EditRowHeight", 1)
	benchmarkEdit(f, "InsertRow", 1)
	benchmarkEdit(f, "InsertRow", 2)
	for w := float32(641); w <= 648; w++ {
		SolveIncremental(f.root, w, 480)
	}
	logLayoutMemory(t, "after edits and eight distinct widths", f.root)
}

func logLayoutMemory(t *testing.T, phase string, root *Node) {
	t.Helper()
	nodes := flatten(root)
	var entries, spills int
	for _, n := range nodes {
		entries += int(n.nmemo)
		if n.memoMore != nil {
			spills++
		}
	}
	t.Logf("%s: nodes=%d node-bytes=%d memo-entry-bytes=%d memo-entries=%d memo-spills=%d spill-bytes=%d", phase, len(nodes), unsafe.Sizeof(Node{}), unsafe.Sizeof(memoEntry{}), entries, spills, uintptr(spills)*unsafe.Sizeof([4]memoEntry{}))
}

func TestIncrementalBenchmarkFixture(t *testing.T) {
	f := newLayoutFixture(1000)
	Solve(f.root, 640, 480)
	benchmarkEdit(f, "EditText", 1)
	if f.leaf.Rect.W != 41 {
		t.Fatalf("edited text width = %v, want 41", f.leaf.Rect.W)
	}
	assertFullSolve(t, f.root, 640, 480)
	benchmarkEdit(f, "EditRowHeight", 1)
	if f.row.Rect.H != 21 {
		t.Fatalf("edited row height = %v, want 21", f.row.Rect.H)
	}
	assertFullSolve(t, f.root, 640, 480)
	benchmarkEdit(f, "InsertRow", 1)
	if len(f.block.Children) != 101 {
		t.Fatal("expected inserted row")
	}
	assertFullSolve(t, f.root, 640, 480)
}

func TestMemoOverflowAfterResizeConservativelyPropagates(t *testing.T) {
	f := newLayoutFixture(10000)
	f.block.AlignSelf = layout.AlignStart
	Solve(f.root, 640, 480)
	for w := float32(641); w <= 648; w++ {
		SolveIncremental(f.root, w, 480)
	}
	if !f.block.memoOverflow {
		t.Fatal("fixture did not overflow block memo")
	}
	s := f.row.Style
	s.Height = 21
	f.row.SetStyle(s)
	calls := countFlex(t)
	SolveIncremental(f.root, 648, 480)
	if calls[f.root] != 1 {
		t.Fatalf("root commits %d, want 1 after overflow", calls[f.root])
	}
	assertFullSolve(t, f.root, 648, 480)
}
