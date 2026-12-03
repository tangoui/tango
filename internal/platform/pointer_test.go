package platform

import "testing"

func TestPointerContentCoordinatesWithNegativeScreenOrigin(t *testing.T) {
	pointer := PointerState{ScreenX: -280, ScreenY: 90, Down: true}
	SetPointerSurface(&pointer, 42, Rect{X: -300, Y: 80, Width: 200, Height: 100})
	if pointer.Surface != 42 || !pointer.OnWindow || !pointer.InContent || pointer.X != 20 || pointer.Y != 10 {
		t.Fatalf("pointer = %+v", pointer)
	}
	SetPointerSurface(&pointer, 42, Rect{X: -300, Y: 100, Width: 200, Height: 100})
	if pointer.Surface != 42 || pointer.InContent {
		t.Fatalf("title bar should hit the window without hitting content: %+v", pointer)
	}
}
