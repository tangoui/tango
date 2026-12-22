package theme

// SliderToken styles Slider.
type SliderToken struct {
	Alias
	RailSize             float32
	RailOverhang         float32 // painted extension past each end of the value range, up to 6 px
	RailBorderWidth      float32 // inset outline width around the rail and its fill
	RailBorderColor      Color
	RailBg               Color
	RailHoverBg          Color
	TrackBg              Color `contrast:"nontext:@Page"`
	TrackHoverBg         Color
	TrackBgDisabled      Color
	HandleSize           float32
	HandleSizeHover      float32
	HandleLineWidth      float32
	HandleLineWidthHover float32
	HandleColor          Color `contrast:"nontext:@Page"` // handle ring
	HandleActiveColor    Color
	HandleColorDisabled  Color
	HandleBg             Color
	// HandleActiveOutlineColor is the halo around a focused (Ant) or
	// hovered / focused (shadcn) handle; zero: none.
	HandleActiveOutlineColor Color `zero:"none"`
	// HandleActiveOutlineWidth is the width of that halo outside the
	// handle (antd outline 6px, shadcn ring-4).
	HandleActiveOutlineWidth float32
	DotSize                  float32
	DotBorderColor           Color // step / mark dot ring off the filled part
}

func deriveSlider(t *Theme) SliderToken {
	k := SliderToken{
		RailSize: t.SliderRailHeight, RailBg: t.FillTertiary, RailHoverBg: t.FillSecondary,
		TrackBg: t.Primary.Border, TrackHoverBg: t.Primary.BorderHover, TrackBgDisabled: t.BgContainerDisabled,
		// antd 6 es/slider/style/index.js prepareComponentToken:
		// handleSize controlHeightLG/4, handleSizeHover controlHeightSM/2,
		// handleLineWidth lineWidth+1, handleLineWidthHover lineWidth+1.5,
		// trackBgDisabled colorBgContainerDisabled, outline 6px.
		HandleSize: 10, HandleSizeHover: 12, HandleLineWidth: 2, HandleLineWidthHover: 2.5,
		HandleColor: t.Primary.Border, HandleActiveColor: t.Primary.Base, HandleColorDisabled: t.TextDisabled,
		HandleBg: t.BgContainer, HandleActiveOutlineColor: Fade(t.Primary.Base, .2), HandleActiveOutlineWidth: 6,
		DotSize: 8, DotBorderColor: t.BorderSecondary,
	}
	switch t.Flavor {
	case Element:
		k.RailBg, k.RailHoverBg = t.Split, t.Split
		k.TrackBg, k.TrackHoverBg, k.HandleColor = t.Primary.Base, t.Primary.Base, t.Primary.Base
		k.HandleActiveColor = t.Primary.Base
		k.HandleSize, k.HandleSizeHover = 20, 24
		k.HandleLineWidthHover = k.HandleLineWidth
		k.HandleActiveOutlineColor, k.HandleActiveOutlineWidth = Color{}, 0
		k.DotSize = 6
		// --el-slider-disabled-color: --el-text-color-placeholder.
		k.TrackBgDisabled, k.HandleColorDisabled = t.TextQuaternary, t.TextQuaternary
	case StyleShadcn:
		k.RailBg, k.RailHoverBg = t.FillSecondary, t.FillSecondary
		k.TrackBg, k.TrackHoverBg, k.HandleColor = t.Primary.Base, t.Primary.Base, t.Primary.Base
		k.HandleActiveColor = t.Primary.Base
		k.HandleSize, k.HandleSizeHover, k.HandleLineWidth, k.HandleLineWidthHover = 16, 16, 1, 1
		// bg-white thumb in light and dark mode.
		k.HandleBg = Hex("#ffffff")
		// ring-4 ring-ring/50: the input halo carries ring/50.
		k.HandleActiveOutlineColor, k.HandleActiveOutlineWidth = t.ControlOutline, 4
		// Disabled fades the whole slider (opacity-50); keep the plain
		// disabled text color for the unused track token.
		k.TrackBgDisabled = t.TextDisabled
		if k.HandleActiveOutlineColor.A == 0 {
			k.HandleActiveOutlineColor = Fade(t.FocusOutline, .5)
		}
	case StyleArco:
		// slider-size-road-width, slider-size-button-width(_active) and slider-border-size-button.
		k.RailSize, k.HandleSize, k.HandleSizeHover, k.HandleLineWidth = 2, 12, 14, 2
		k.RailBg, k.RailHoverBg = t.FillSecondary, t.FillSecondary
		k.TrackBgDisabled = t.FillSecondary
	}
	return k
}
