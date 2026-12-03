package windows

import "testing"

func TestPointerMonitorCoordinatesAndPrimaryButton(t *testing.T) {
	// The sample uses the cursor monitor's 192 DPI, regardless of the
	// primary monitor's DPI or the window under the cursor.
	sample := pointerScreenState(-1600, 450, 192, "left")
	if sample.ScreenX != -800 || sample.ScreenY != 225 || sample.DisplayID != "left" {
		t.Fatalf("pointer position on the cursor monitor = %+v", sample)
	}
	if got := primaryMouseKey(false); got != 1 {
		t.Fatalf("primary key = %d", got)
	}
	if got := primaryMouseKey(true); got != 2 {
		t.Fatalf("swapped primary key = %d", got)
	}
}
