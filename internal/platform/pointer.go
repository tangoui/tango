package platform

// PointerState reports the desktop cursor and the first native surface under it.
// X/Y are content-relative logical coordinates when InContent is true.
type PointerState struct {
	Surface          SurfaceID
	OnWindow         bool
	ScreenX, ScreenY int
	DisplayID        string
	X, Y             int
	Down, InContent  bool
}

func SetPointerSurface(p *PointerState, id SurfaceID, content Rect) {
	p.OnWindow = true
	p.Surface = id
	p.X, p.Y = p.ScreenX-content.X, p.ScreenY-content.Y
	p.InContent = p.X >= 0 && p.Y >= 0 && p.X < content.Width && p.Y < content.Height
}

type PointerReader interface {
	ReadPointer() (PointerState, error)
}
