package main

import (
	"bufio"
	"fmt"
	"io"
	"log"
	"os"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/terminal"
)

// scrollBench moves the viewport across retained history while the example
// draws using its normal window and renderer.
type scrollBench struct {
	last              time.Time
	samples           []time.Duration
	offset, direction int
	done              bool
}

const scrollBenchFrames = 600

func (b *scrollBench) frame(c *ui.Context, rows int) {
	if b.done || c.Now().Equal(b.last) {
		return
	}
	v := term.Lock()
	s := v.Screen()
	if s.ScrollbackLen() < rows {
		term.Unlock()
		keepFraming()
		return
	}
	if !b.last.IsZero() {
		b.samples = append(b.samples, c.Now().Sub(b.last))
	}
	b.last = c.Now()
	if b.direction == 0 {
		b.direction = 1
	}
	// Traverse the full history in one direction, then reverse.
	b.offset += b.direction * max(1, rows/(scrollBenchFrames/2))
	if b.offset >= rows || b.offset <= 0 {
		b.offset = min(max(0, b.offset), rows)
		b.direction = -b.direction
	}
	s.SetViewOffset(b.offset)
	term.Unlock()
	if len(b.samples) == scrollBenchFrames {
		b.done = true
		var timeTaken time.Duration
		for _, interval := range b.samples {
			timeTaken += interval
		}
		log.Printf("terminal: bench-scroll %d retained rows, %.2f fps",
			rows, float64(len(b.samples))/timeTaken.Seconds())
		report("scroll frames", b.samples)
		return
	}
	keepFraming()
}

type preloadedConn struct {
	terminal.Conn
	first io.Reader
}

func (c *preloadedConn) Read(b []byte) (int, error) { return c.first.Read(b) }

func scrollBenchmarkConnection(conn terminal.Conn, rows int) terminal.Conn {
	r, w := io.Pipe()
	go func() {
		bw := bufio.NewWriter(w)
		for i := 1; i <= rows+512; i++ {
			if _, err := fmt.Fprintf(bw, "Scrollback row %06d / terminal rendering benchmark\r\n", i); err != nil {
				return
			}
		}
		w.CloseWithError(bw.Flush())
	}()
	return &scrollInputConn{preloadedConn: preloadedConn{Conn: conn, first: io.MultiReader(r, conn)}, r: r}
}

type scrollInputConn struct {
	preloadedConn
	r *io.PipeReader
}

func (c *scrollInputConn) Close() error {
	c.r.Close()
	return c.Conn.Close()
}

// parseScrollBenchRows accepts zero to leave the example interactive.
func parseScrollBenchRows(rows int) {
	if rows < 0 || rows > 100_000 {
		fmt.Fprintln(os.Stderr, "-bench-scroll requires a row count between 0 and 100000")
		os.Exit(2)
	}
}
