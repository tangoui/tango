package theme

import (
	"time"

	"github.com/tangoui/tango/ui/paint"
)

// Arco returns the Arco Design token set. Use Dark for the dark variant.
func Arco(opts ...Option) *Theme { return arcoCore(collect(opts), true) }

// arcoSurfaces holds color-bg-1 through color-bg-5 from global.less.
func arcoSurfaces(dark bool) [5]Color {
	if dark {
		return [5]Color{Hex("#17171a"), Hex("#232324"), Hex("#2a2a2b"), Hex("#313132"), Hex("#373739")}
	}
	white := Hex("#ffffff")
	return [5]Color{white, white, white, white, white}
}

func arcoCore(o options, full bool) *Theme {
	t := &Theme{Name: "arco", Flavor: StyleArco, Dark: o.dark, arcoPrimary: o.primary}
	// Arco's preset seeds in theme/color/compiled-colors.less.
	t.Primary = arcoPalette(Hex("#165dff"), o.dark)
	t.Success = arcoPalette(Hex("#00b42a"), o.dark)
	t.Warning = arcoPalette(Hex("#ff7d00"), o.dark)
	t.Error = arcoPalette(Hex("#f53f3f"), o.dark)
	if o.dark {
		// The compiled preset arcoblue-5 and orange-5 differ from the JS generator.
		t.Primary.Hover, t.Primary.TextHover, t.Primary.Shades[4] = Hex("#306eff"), Hex("#306eff"), Hex("#306eff")
		t.Warning.Hover, t.Warning.TextHover, t.Warning.Shades[4] = Hex("#ff8b1f"), Hex("#ff8b1f"), Hex("#ff8b1f")
	}
	if o.primary != nil {
		t.Primary = arcoPalette(*o.primary, o.dark)
	}
	t.Info = t.Primary
	if o.dark {
		for _, p := range []*Palette{&t.Primary, &t.Success, &t.Warning, &t.Error, &t.Info} {
			// dark-color-{primary,success,warning,danger,link}-light-1 through -4.
			p.Bg, p.BgHover = Fade(p.Base, .2), Fade(p.Base, .35)
			p.Border, p.BorderHover = Fade(p.Base, .5), Fade(p.Base, .65)
		}
	}

	t.RadiusSM, t.Radius, t.RadiusLG, t.RadiusXS = 2, 4, 8, 2          // border-radius-small/medium/large
	t.ControlHeightSM, t.ControlHeight, t.ControlHeightLG = 28, 32, 36 // size-small/default/large
	if o.compact {
		t.ControlHeightSM, t.ControlHeight, t.ControlHeightLG = 24, 28, 32 // size-mini/small/default
	}
	t.FontSizeSM, t.FontSize, t.FontSizeLG, t.FontSizeXL = 12, 14, 16, 20                                               // font-size-body-1/body-3/title-1/title-2
	t.Heading = [5]float32{36, 32, 28, 24, 20}                                                                          // typography-font-size-h1..h5
	t.LineHeight, t.FontWeightStrong = 1.5715, 500                                                                      // line-height-base, font-weight-500
	t.LineWidth = 1                                                                                                     // border-1
	t.PaddingXXS, t.PaddingXS, t.PaddingSM, t.Padding, t.PaddingMD, t.PaddingLG, t.PaddingXL = 4, 8, 12, 16, 20, 24, 32 // spacing-2/4/6/7/8/9/10
	t.MarginXS, t.MarginSM, t.Margin, t.MarginMD, t.MarginLG, t.MarginXL = 8, 12, 16, 20, 24, 32                        // spacing-4/6/7/8/9/10
	t.DurationFast, t.DurationMid, t.DurationSlow = 100*time.Millisecond, 200*time.Millisecond, 300*time.Millisecond    // transition-duration-1..3

	// The renderer rounds the line-height-base multiples to logical pixels.
	t.LineHeights = map[float32]float32{12: 19, 13: 20, 14: 22, 16: 25, 20: 31, 24: 38}

	bg := arcoSurfaces(o.dark)
	t.BgLayout, t.BgContainer, t.BgElevated = bg[0], bg[1], bg[4]
	t.Text, t.TextSecondary, t.TextTertiary, t.TextQuaternary = Hex("#1d2129"), Hex("#4e5969"), Hex("#86909c"), Hex("#c9cdd4") // color-text-1..4
	t.BorderSecondary, t.Border, t.BorderHover, t.Split = Hex("#f2f3f5"), Hex("#e5e6eb"), Hex("#c9cdd4"), Hex("#86909c")       // color-border-1..4
	t.FillQuaternary, t.FillTertiary, t.FillSecondary, t.Fill = Hex("#f7f8fa"), Hex("#f2f3f5"), Hex("#e5e6eb"), Hex("#c9cdd4") // color-fill-1..4
	t.BgSpotlight = Hex("#1d2129")                                                                                             // color-tooltip-bg
	t.BgMask = Fade(t.Text, .6)                                                                                                // mask-color-bg
	t.TextOnPrimary = Hex("#ffffff")                                                                                           // color-white
	t.SecondaryBg, t.SecondaryBgHover = t.FillTertiary, t.FillSecondary                                                        // color-secondary, color-secondary-hover
	t.SwitchHandle = Hex("#ffffff")                                                                                            // color-bg-white
	if o.dark {
		t.Text, t.TextSecondary, t.TextTertiary, t.TextQuaternary = RGBA(255, 255, 255, .9), RGBA(255, 255, 255, .7), RGBA(255, 255, 255, .5), RGBA(255, 255, 255, .3)
		t.BorderSecondary, t.Border, t.BorderHover, t.Split = Hex("#2e2e30"), Hex("#484849"), Hex("#5f5f60"), Hex("#929293")
		t.FillQuaternary, t.FillTertiary, t.FillSecondary, t.Fill = RGBA(255, 255, 255, .04), RGBA(255, 255, 255, .08), RGBA(255, 255, 255, .12), RGBA(255, 255, 255, .16)
		t.BgSpotlight = bg[4]                                                                    // dark-color-tooltip-bg
		t.BgMask = Fade(bg[0], .6)                                                               // dark-mask-color-bg
		t.TextOnPrimary = t.Text                                                                 // dark-color-white
		t.SecondaryBg, t.SecondaryBgHover = Fade(Hex("#dfdfdf"), .08), Fade(Hex("#c5c5c5"), .16) // dark-color-secondary / dark-color-secondary-hover
		t.SwitchHandle = Hex("#f6f6f6")                                                          // dark-color-bg-white
	}

	t.TextHeading, t.SecondaryText, t.TextDisabled = t.Text, t.Text, t.TextQuaternary
	t.TextOnSolid, t.TextOnSpotlight = t.TextOnPrimary, t.TextOnPrimary
	t.TextLink, t.TextLinkHover, t.TextLinkActive = t.Primary.Base, t.Primary.Hover, t.Primary.Active // color-link-6/5/7
	t.FillAlter, t.BgContainerDisabled = t.FillQuaternary, t.FillTertiary
	t.BgTextHover, t.BgTextActive = t.FillTertiary, t.FillSecondary
	t.ItemHoverBg, t.ItemSelectedBg, t.ItemSelected = t.FillTertiary, t.Primary.Bg, t.Primary.Base
	t.ControlFocusBorder = t.Primary.Base                                                       // input-color-border_focus
	t.FocusOutline, t.FocusRing, t.FocusRingWidth = t.Primary.Shades[2], t.Primary.Shades[2], 2 // btn-primary-color-box-shadow, btn-box-shadow-radius
	t.Shadow = []paint.Shadow{sh(0, 2, 5, 0, RGBA(0, 0, 0, .1))}                                // shadow1-down / popup-box-shadow-base
	t.ShadowSecondary = []paint.Shadow{sh(0, 4, 10, 0, RGBA(0, 0, 0, .1))}                      // shadow2-down
	t.ShadowTertiary = []paint.Shadow{sh(0, 0, 5, 0, RGBA(0, 0, 0, .1))}                        // shadow1-center
	t.TooltipShadow = t.Shadow

	// These defaults are used by the component token derivations.
	t.ControlPaddingH, t.ControlPaddingHSM = 12, 8 // spacing-6/4
	t.ButtonFontWeight, t.LabelFontWeight = 400, 400
	t.ButtonPaddingH, t.ButtonPaddingHSM, t.ButtonPaddingHLG = 15, 15, 19 // btn-size-default/small/large-padding-horizontal
	t.ControlBg, t.ControlBgHover = t.FillTertiary, t.FillSecondary
	t.AddonBg, t.AddonText = t.FillTertiary, t.Text
	t.ButtonDangerBg = t.Error.Base
	t.CheckboxSize, t.CheckboxRadius = 14, t.RadiusSM
	t.SwitchHeight, t.SwitchWidth = 24, 40 // switch-size-default, switch-circle-default-width
	t.SwitchHandleOff = t.SwitchHandle
	t.SwitchOffBg, t.SwitchOffBgHover = t.Fill, t.BorderHover
	t.RateStar, t.RateStarEmpty = arcoPalette(Hex("#f7ba1e"), o.dark).Base, t.FillSecondary // rate-color-bg_active/default
	t.SliderRailHeight = 4
	t.StatusDefault = t.TextQuaternary
	t.AvatarBg, t.AvatarText = t.Fill, t.TextOnPrimary
	t.SkeletonBg, t.SkeletonHighlight, t.SkeletonIcon = t.FillTertiary, t.FillSecondary, t.Fill
	t.PopupBorder = t.Border
	t.MarkBg = arcoPalette(Hex("#fadc19"), o.dark).Shades[3] // typography-text-color-bg-mark / yellow-4
	t.MarkText = Hex("#000000")                              // The browser supplies the mark element's text color.
	t.Illustration = defaultIllustration(o.dark, t.Primary, t.Border, t.BorderSecondary)
	t.HeaderHeight, t.SiderWidth, t.SiderCollapsed, t.MenuItemHeight = 56, 208, 64, 40
	t.HeaderBg, t.SiderLightBg, t.SiderBg = t.BgContainer, t.BgContainer, Hex("#232324") // color-menu-dark-bg
	t.SiderSubmenuBg, t.SiderText, t.SiderTextActive = t.SiderBg, RGBA(255, 255, 255, .7), Hex("#ffffff")
	t.SiderItemHoverBg = RGBA(255, 255, 255, .04) // color-menu-dark-hover
	t.TablePaddingV, t.TablePaddingH = 12, 16
	t.TableHeaderBg, t.TableRowHoverBg = t.FillQuaternary, t.FillTertiary
	t.TableHeaderText, t.TableHeaderWeight = t.Text, t.FontWeightStrong
	t.TableSorterIdle, t.TableFixedShadowAlpha = t.TextTertiary, .1
	t.SegmentedBg, t.SegmentedSelectedBg, t.TabsHeaderBg = t.FillTertiary, t.BgContainer, t.FillQuaternary
	if full {
		t.Icons = ArcoIcons()
		t.deriveComponents(o.components)
	}
	return t
}
