package videoview

import "image"

// D3D11Device serializes libmpv's native rendering with Tango's immediate
// context. Callbacks run while the device owns that context.
type D3D11Device interface {
	VideoContext(func(device uintptr) error) error
	NewVideoTexture(image.Point) (D3D11Texture, error)
}

type D3D11Texture interface {
	TextureHandle() uintptr
	Render(func(texture uintptr) error) error
	Close()
}
