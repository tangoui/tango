package windows

import (
	"testing"
	"time"
)

func TestWebViewStartupRetry(t *testing.T) {
	for _, hr := range []uint32{0x800700aa, 0x80070020, 0x80070021} {
		var total time.Duration
		var previous time.Duration
		for attempt := 0; attempt < 12; attempt++ {
			delay := webViewRetryDelay(hr, attempt)
			if delay == 0 {
				if attempt == 0 || total < time.Second || total > 5*time.Second {
					t.Fatalf("HRESULT %#x: stopped at attempt %d, after %s", hr, attempt, total)
				}
				break
			}
			if delay < previous || attempt == 11 {
				t.Fatalf("HRESULT %#x: attempt %d, delay %s", hr, attempt, delay)
			}
			previous = delay
			total += delay
		}
	}
	for _, hr := range []uint32{0, 0x80004005, 0x80070005, 0x80070002} {
		if got := webViewRetryDelay(hr, 0); got != 0 {
			t.Errorf("HRESULT %#x is not retryable, got %s", hr, got)
		}
	}
}
