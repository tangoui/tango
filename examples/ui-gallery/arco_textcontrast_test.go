package main

import (
	"fmt"
	"image/color"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/theme"
)

// The official token/use pairs are documented in docs/specs/align/arco-contrast.md.
// Probe the actual token read by the renderer because color-text-4 and fill-4
// share an RGB value. The rendered measurement still uses the original colors.
type arcoContrastKey struct {
	theme, token, purpose string
}

type arcoContrastRule struct {
	key        arcoContrastKey
	field      func(*theme.Theme) *theme.Color
	pages      string      // space-separated audited pages, for shared global tokens
	background theme.Color // zero allows the measured background of the component
}

var arcoContrastRules = []arcoContrastRule{
	{arcoContrastKey{"arco", "TextDisabled", "disabled control or label"}, func(t *theme.Theme) *theme.Color { return &t.TextDisabled }, "Button Calendar CalendarAlign CalendarRange Cascader CascaderAdvanced CheckAll CheckCard CheckableTag CheckableTagAlign Checkbox Collapse CollapseAlign Compact ConfigProvider Conversations DatePicker DatePickerAlign DateTimePicker FormFields FormList InputNumber InputTag MenuAlign Menubar MultiSelect OTP PageContainer PaginationAlign PaginationMore Radio RangePicker Segmented Select SelectAdvanced SelectAlign ShadButtonStates Tabs TabsAlign TabsLayout TextArea TimePicker TimeSelect Transfer Tree TreeAlign TreeSelect TreeSelectStrategy Typography Upload VirtualTree", theme.Color{}},
	{arcoContrastKey{"arco", "Calendar.ItemOutColor", "date outside current month"}, func(t *theme.Theme) *theme.Color { return &t.Components.Calendar.ItemOutColor }, "", theme.Color{}},
	{arcoContrastKey{"arco", "DatePicker.CellOutColor", "date outside current view"}, func(t *theme.Theme) *theme.Color { return &t.Components.DatePicker.CellOutColor }, "", theme.Color{}},
	{arcoContrastKey{"arco", "DatePicker.CellDisabledColor", "disabled date"}, func(t *theme.Theme) *theme.Color { return &t.Components.DatePicker.CellDisabledColor }, "", theme.Color{}},
	{arcoContrastKey{"arco", "DatePicker.TimeCellDisabledColor", "disabled time option"}, func(t *theme.Theme) *theme.Color { return &t.Components.DatePicker.TimeCellDisabledColor }, "", theme.Color{}},
	{arcoContrastKey{"arco", "Breadcrumb.SeparatorColor", "breadcrumb separator"}, func(t *theme.Theme) *theme.Color { return &t.Components.Breadcrumb.SeparatorColor }, "", theme.Color{}},
	{arcoContrastKey{"arco", "Tag.DisabledColor", "disabled tag label"}, func(t *theme.Theme) *theme.Color { return &t.Components.Tag.DisabledColor }, "TagAlign", theme.Color{}},
	{arcoContrastKey{"arco", "Avatar.Color", "default avatar label"}, func(t *theme.Theme) *theme.Color { return &t.Components.Avatar.Color }, "", theme.Hex("#c9cdd4")},
	{arcoContrastKey{"arco-dark", "TextOnSolid", "avatar label on custom yellow background"}, func(t *theme.Theme) *theme.Color { return &t.TextOnSolid }, "Badge List", theme.Hex("#ffbf00")},
}

type renderedContrastRun struct {
	key       string
	color, bg color.NRGBA
	message   string
	avatar    bool
}

// Glyph identity and position match the same text run after changing only
// color tokens. Multiple runs at the same position must all agree on the token.
func contrastGlyphKey(tx paint.Text) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%v", tx.Origin)
	for _, g := range tx.Glyphs {
		fmt.Fprintf(&b, "/%d,%g,%g,%g,%g", g.ID, g.Size, g.X, g.Y, g.Skew)
	}
	return b.String()
}

func checkArcoContrastDefaults(d *ui.Driver, th *theme.Theme, variant, page string, low []renderedContrastRun, counts map[arcoContrastKey]int) []renderedContrastRun {
	if len(low) == 0 {
		return low
	}
	type probe struct {
		rule     arcoContrastRule
		original color.NRGBA
	}
	markers := map[color.NRGBA]probe{}
	for i, rule := range arcoContrastRules {
		if rule.key.theme != variant || (rule.pages != "" && !strings.Contains(" "+rule.pages+" ", " "+page+" ")) {
			continue
		}
		field := rule.field(th)
		stock := theme.Hex("#c9cdd4")
		if rule.key.token == "Avatar.Color" {
			stock = theme.Hex("#ffffff")
		} else if rule.key.theme == "arco-dark" {
			stock = theme.RGBA(255, 255, 255, .9)
		}
		if *field != stock {
			continue
		}
		marker := color.NRGBA{R: 13, B: uint8(i + 1), A: field.A}
		markers[marker] = probe{rule, *field}
		*field = marker
	}
	// Run the same page with a fresh theme, preserving control state. No
	// marker is used to compute contrast or to alter the reported ratio.
	d.SetTheme(th)
	d.Settle()
	var texts []paint.Text
	for _, op := range d.Runner().List().Ops {
		if tx, ok := op.(paint.Text); ok {
			texts = append(texts, tx)
		}
	}
	painted := map[string]color.NRGBA{}
	for i, key := range contrastGlyphKeys(texts) {
		painted[key] = texts[i].Color
	}
	var remaining []renderedContrastRun
	for _, run := range low {
		p, ok := markers[painted[run.key]]
		if ok && run.color == p.original && (p.rule.background.A == 0 || run.bg == p.rule.background) && (p.rule.key.token != "TextOnSolid" || run.avatar) {
			counts[p.rule.key]++
		} else {
			remaining = append(remaining, run)
		}
	}
	return remaining
}

// Two visually identical colors can have different purposes. Only the text
// that actually reads the audited disabled token may be DesignDefault.
func TestArcoContrastDefaultsRequireToken(t *testing.T) {
	th := theme.Arco()
	d := ui.NewDriver(func(c *ui.Context) {
		ui.Text(c, "disabled").Disabled()
		ui.Text(c, "ordinary").Color(c.Theme.TextQuaternary)
		ui.Text(c, "custom").Color(theme.Hex("#c9cdd4"))
	}, ui.DriverOptions{Width: 320, Height: 240, Theme: th})
	defer d.Runner().Close()
	d.Settle()
	var texts []paint.Text
	for _, op := range d.Runner().List().Ops {
		if tx, ok := op.(paint.Text); ok {
			texts = append(texts, tx)
		}
	}
	var low []renderedContrastRun
	for i, key := range contrastGlyphKeys(texts) {
		if texts[i].Color == th.TextDisabled {
			low = append(low, renderedContrastRun{key: key, color: texts[i].Color, bg: th.BgContainer})
		}
	}
	if len(low) != 3 {
		t.Fatalf("found %d identical-color runs, want 3", len(low))
	}
	counts := map[arcoContrastKey]int{}
	remaining := checkArcoContrastDefaults(d, theme.Arco(), "arco", "Typography", low, counts)
	if len(remaining) != 2 || counts[arcoContrastRules[0].key] != 1 {
		t.Fatalf("remaining=%d, defaults=%v", len(remaining), counts)
	}
}

// Without a font for them, different labels are drawn alike, and controls
// that draw in layers of their own have the same origin.
func TestArcoContrastDefaultsTellEqualLabelsApart(t *testing.T) {
	d := ui.NewDriver(func(c *ui.Context) {
		ui.Radio(c, "same", false)
		ui.Radio(c, "same", false).Disabled(true)
	}, ui.DriverOptions{Width: 320, Height: 240, Theme: theme.Arco()})
	defer d.Runner().Close()
	d.Settle()
	var texts []paint.Text
	for _, op := range d.Runner().List().Ops {
		if tx, ok := op.(paint.Text); ok {
			texts = append(texts, tx)
		}
	}
	th := theme.Arco()
	var low []renderedContrastRun
	for i, key := range contrastGlyphKeys(texts) {
		if texts[i].Color == th.TextDisabled {
			low = append(low, renderedContrastRun{key: key, color: texts[i].Color, bg: th.BgContainer})
		}
	}
	if len(texts) != 2 || len(low) != 1 {
		t.Fatalf("%d labels, %d disabled", len(texts), len(low))
	}
	if remaining := checkArcoContrastDefaults(d, th, "arco", "Radio", low, map[arcoContrastKey]int{}); len(remaining) != 0 {
		t.Fatal("the disabled label was not told from the other one")
	}
}

// contrastGlyphKeys returns a key for each of the texts of a list. Those that
// are drawn alike are told apart by their order.
func contrastGlyphKeys(texts []paint.Text) []string {
	keys, seen := make([]string, len(texts)), map[string]int{}
	for i, tx := range texts {
		key := contrastGlyphKey(tx)
		seen[key]++
		keys[i] = fmt.Sprint(key, "#", seen[key])
	}
	return keys
}
