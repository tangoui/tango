package main

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/examples/ui-gallery/gallery"
	"github.com/tangoui/tango/internal/corehook"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/theme"
)

// Restrict each exception to the observed pages and exact callback.
// A different painter on the same page still requires review.
var scrollCoverageDebt = []struct {
	painter, reason string
	pages           []string
}{
	{"(*CommandW).item.func3", "command reads mutable paint options", []string{
		"Command",
		"Command-Dark",
		"Command-Element",
		"CommandAlign",
	}},
	{"(*ConversationsW).item.func2", "conversation row pointer hit testing", []string{
		"Conversations",
	}},
	{"(*ConversationsW).item.func5.func1", "conversation loading icon clock", []string{
		"Conversations",
	}},
	{"(*DatePickerW).paint-fm", "date field clear hit rectangle and text input", []string{
		"DatePickerAlign",
		"DatePickerAlign-Dark",
		"DatePickerAlign-Element",
		"ProFieldMore",
		"ProFieldMore-dark",
		"ProFieldMore-element",
		"ProForm",
		"ProForm-dark",
		"ProForm-element",
		"ProFormFieldSet",
		"ProFormFieldSet-dark",
		"ProFormFieldSet-element",
		"QueryFilter",
		"QueryFilter-dark",
		"QueryFilter-element",
		"RangePickerPicker",
		"RangePickerPicker-Dark",
		"RangePickerPicker-Element",
		"SchemaForm",
		"SchemaForm-dark",
		"SchemaForm-element",
		"TableEdit",
		"TableEdit-dark",
		"TableEdit-element",
	}},
	{"(*InputW).paintBox-fm", "Input eye and clear hit rectangles", []string{
		"ConfigProvider-en-US-Data",
		"ConfigProvider-ja-JP-Data",
		"ConfigProvider-zh-TW-Data",
		"FormDependency",
		"FormDependency-dark",
		"FormDependency-element",
		"JSONView",
		"LogView",
		"LogViewLarge",
		"LoginForm",
		"LoginForm-dark",
		"LoginForm-element",
		"LoginFormPage",
		"LoginFormPage-dark",
		"LoginFormPage-element",
		"MobileNav",
		"ProFieldMore",
		"ProFieldMore-dark",
		"ProFieldMore-element",
		"ProForm",
		"ProForm-dark",
		"ProForm-element",
		"ProFormAlign",
		"ProFormFieldSet",
		"ProFormFieldSet-dark",
		"ProFormFieldSet-element",
		"ProFormGroup",
		"ProFormGroup-Dark",
		"ProFormGroup-Element",
		"ProPatternForm",
		"ProPatternList",
		"ProPatternLogin",
		"ProTable",
		"ProTable-dark",
		"ProTable-element",
		"QueryFilter",
		"QueryFilter-dark",
		"QueryFilter-element",
		"SchemaForm",
		"SchemaForm-dark",
		"SchemaForm-element",
		"StepsForm",
		"StepsForm-dark",
		"StepsForm-element",
		"Transfer",
		"Transfer-Dark",
		"Transfer-Element",
		"TransferAdvanced",
		"TransferAdvanced-Dark",
		"TransferAdvanced-Element",
	}},
	{"(*ProgressW).paint-fm", "progress clock", []string{
		"Progress",
		"Progress-dark",
		"Progress-element",
	}},
	{"(*QRCodeW).paint-fm", "QR loading clock", []string{
		"QRCode",
		"QRCode-dark",
		"QRCode-element",
	}},
	{"(*RadioGroupW).build.func5", "selected radio border uses child screen bounds", []string{
		"Calendar",
		"Calendar-dark",
		"Calendar-element",
		"CalendarAlign",
		"CalendarAlign-dark",
		"CalendarAlign-element",
		"FormDependency",
		"FormDependency-dark",
		"FormDependency-element",
		"ProForm",
		"ProForm-dark",
		"ProForm-element",
		"RadioAlign",
	}},
	{"(*RangePickerW).paint-fm", "range clear hit rectangle and text input", []string{
		"ProFieldMore",
		"ProFieldMore-dark",
		"ProFieldMore-element",
		"ProPatternForm",
		"QueryFilter",
		"QueryFilter-dark",
		"QueryFilter-element",
		"RangePicker",
		"RangePicker-Dark",
		"RangePicker-Element",
		"RangePickerPicker",
		"RangePickerPicker-Dark",
		"RangePickerPicker-Element",
	}},
	{"(*RateW).paint-fm", "rate preview follows the pointer", []string{
		"Rate",
		"Rate-Dark",
		"Rate-Element",
		"RateAlign",
	}},
	{"(*RichTextW).paint-fm", "RichText link hit rectangles and selection origin", []string{
		"Approval",
		"Bubble",
		"BubbleList",
		"Markdown",
		"Markdown-Dark",
		"Markdown-Element",
		"MarkdownEditor",
		"MarkdownEditor-Dark",
		"MarkdownEditor-Element",
		"ToolCall",
	}},
	{"(*SelectW).paint-fm", "select loading clock", []string{
		"SelectAlign",
	}},
	{"(*SelectW).paintValue-fm", "select search input and caret", []string{
		"SelectAlign",
	}},
	{"(*SenderW).build.func2", "sender editor caret and text layout", []string{
		"Sender",
	}},
	{"(*SpinW).indicator.func2", "spin indicator clock", []string{
		"Loading",
		"Spin",
		"SpinAlign",
	}},
	{"(*StatusBarItemW).paint-fm", "status loading clock", []string{
		"StatusBar",
	}},
	{"(*TextAreaW).paintText-fm", "text area editing and caret location", []string{
		"MarkdownEditor",
		"MarkdownEditor-Dark",
		"MarkdownEditor-Element",
		"ProPatternForm",
		"TextArea",
		"TextArea-Dark",
		"TextArea-Element",
	}},
	{"(*ThoughtChainW).step.func2.func1", "running step clock", []string{
		"ThoughtChain",
	}},
	{"(*TimeRangePickerW).paint-fm", "time range clear hit rectangle", []string{
		"RangePickerPicker",
		"RangePickerPicker-Dark",
		"RangePickerPicker-Element",
		"TimePickerAlign",
		"TimePickerAlign-Dark",
		"TimePickerAlign-Element",
	}},
	{"(*UploadW).listItem.func4", "upload progress clock", []string{
		"Upload",
		"Upload-Dark",
		"Upload-Element",
	}},
	{"(*UploadW).pictureItem.func2", "upload picture clock", []string{
		"Upload",
		"Upload-Dark",
		"Upload-Element",
	}},
	{"(*WindowControlsW).traffic.func1.2", "window controls track pointer over parent", []string{
		"TitleBar",
	}},
	{"(*dtField).paintFrame-fm", "date field clear hit rectangle", []string{
		"ProFieldTypes",
		"ProFieldTypes-dark",
		"ProFieldTypes-element",
		"TimePicker",
		"TimePicker-Dark",
		"TimePicker-Element",
		"TimePickerAlign",
		"TimePickerAlign-Dark",
		"TimePickerAlign-Element",
	}},
	{"(*dtField).paintText-fm", "date text editing and IME location", []string{
		"ProFieldTypes",
		"ProFieldTypes-dark",
		"ProFieldTypes-element",
		"TimePicker",
		"TimePicker-Dark",
		"TimePicker-Element",
		"TimePickerAlign",
		"TimePickerAlign-Dark",
		"TimePickerAlign-Element",
	}},
	{"(*selector).paint-fm", "selector pointer hover and clear hit rectangle", []string{
		"Cascader",
		"Cascader-Dark",
		"Cascader-Element",
		"CascaderAdvanced",
		"CascaderAdvanced-Dark",
		"CascaderAdvanced-Element",
		"DatePickerMultiple",
		"DatePickerMultiple-Dark",
		"DatePickerMultiple-Element",
		"ProFieldTypes",
		"ProFieldTypes-dark",
		"ProFieldTypes-element",
		"SelectAdvanced",
		"SelectAdvanced-Dark",
		"SelectAdvanced-Element",
		"SelectAlign",
		"TreeSelect",
		"TreeSelect-Dark",
		"TreeSelect-Element",
		"TreeSelectStrategy",
		"TreeSelectStrategy-Dark",
		"TreeSelectStrategy-Element",
	}},
	{"(*selector).paintEditor-fm", "selector search editor and IME location", []string{
		"Cascader",
		"Cascader-Dark",
		"Cascader-Element",
		"TreeSelect",
		"TreeSelect-Dark",
		"TreeSelect-Element",
	}},
	{"(*tblFrame).cell.func4", "transposed row header lacks a stable cell paint key", []string{
		"TableTranspose",
		"TableTranspose-dark",
		"TableTranspose-element",
	}},
	{"OTP.func1.func3", "OTP caret clock and IME location", []string{
		"OTP",
		"OTP-Dark",
		"OTP-Element",
		"OTPAlign",
	}},
	{"Spin.func2", "spin indicator clock", []string{
		"ChartTiny",
		"ChartTiny-Dark",
		"ChartTiny-Element",
		"ConfigProvider",
		"PageLoading",
		"Spin",
		"SpinAlign",
	}},
	{"chatHeader.func3.3", "running chain clock", []string{
		"ToolCall",
	}},
	{"cmpJoin.func1", "compact wrapper around an unregistered painter", []string{
		"Compact",
		"Compact-Dark",
		"Compact-Element",
		"Search",
		"Search-Dark",
		"Search-Element",
		"TitleBar",
		"VirtualTree",
		"VirtualTree-Dark",
		"VirtualTree-Element",
	}},
	{"selectorTag.func2", "tag close pointer location", []string{
		"Cascader",
		"Cascader-Dark",
		"Cascader-Element",
		"CascaderAdvanced",
		"CascaderAdvanced-Dark",
		"CascaderAdvanced-Element",
		"DatePickerMultiple",
		"DatePickerMultiple-Dark",
		"DatePickerMultiple-Element",
		"SelectAdvanced",
		"SelectAdvanced-Dark",
		"SelectAdvanced-Element",
		"SelectAlign",
		"TreeSelect",
		"TreeSelect-Dark",
		"TreeSelect-Element",
		"TreeSelectStrategy",
		"TreeSelectStrategy-Dark",
		"TreeSelectStrategy-Element",
	}},
}

func checkScrollDebt(t *testing.T, page, name string) {
	t.Helper()
	painter := strings.TrimPrefix(name, "github.com/tangoui/tango/ui.")
	for _, debt := range scrollCoverageDebt {
		if painter == debt.painter && debt.reason != "" && slices.Contains(debt.pages, page) {
			return
		}
	}
	t.Errorf("unreviewed scroll fallback on %s: %s", page, name)
}

func TestGalleryScrollCoverage(t *testing.T) {
	runGalleryScrollCoverage(t, nil)
}

func runGalleryScrollCoverage(t *testing.T, observe func(any)) {
	var table strings.Builder
	fmt.Fprintln(&table, "page\tvariant\tlayered\tfallback\tanimating\tpainters")
	var layered, fallback, animating, scrollable int
	for _, p := range gallery.Pages() {
		for _, mode := range []string{"Default", "RTL", "Dark", "Zoom"} {
			t.Run(p.Name+"/"+mode, func(t *testing.T) {
				a, b, moving, painters, ok := measureGalleryScrollCoverage(t, p, mode, observe)
				if !ok {
					t.Skip("no visible scroll range")
				}
				scrollable++
				layered += a
				fallback += b
				animating += moving
				names := slices.Sorted(maps.Keys(painters))
				counts := make([]string, 0, len(names))
				for _, name := range names {
					checkScrollDebt(t, p.Name, name)
					counts = append(counts, fmt.Sprintf("%s=%d", name, painters[name]))
				}
				row := fmt.Sprintf("%s\t%s\t%d\t%d\t%d\t%s", p.Name, mode, a, b, moving, strings.Join(counts, ","))
				t.Log(row)
				fmt.Fprintln(&table, row)
			})
		}
	}
	if scrollable == 0 || layered == 0 {
		t.Fatalf("fixture observed %d scrollable page variants and %d translated painters", scrollable, layered)
	}
	t.Logf("total: %d variants, %d translated, %d registration fallbacks, %d animating (%.2f%%)", scrollable, layered, fallback, animating,
		100*float64(fallback)/float64(layered+fallback+animating))
	if fallback*20 > layered+fallback+animating {
		t.Errorf("unregistered scroll painters exceed 5%%: %d of %d", fallback, layered+fallback+animating)
	}
	if path := os.Getenv("TANGO_COVERAGE_OUT"); path != "" {
		if err := os.WriteFile(path, []byte(table.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func measureGalleryScrollCoverage(t *testing.T, page gallery.Page, mode string, observe func(any)) (layered, fallback, animating int, painters map[string]int, moved bool) {
	t.Helper()
	dash, ov = newDash(), newOverlayState()
	render := page.Render
	if !page.Bare {
		render = func(c *ui.Context) {
			ui.Scroll(c, func() { gallery.Frame(c, page.Title, func() { page.Render(c) }) }, layout.Grow(1))
		}
	}
	options := ui.RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true, Clock: func() time.Time {
		return time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
	}}
	switch mode {
	case "RTL":
		render = rtlPage(render)
	case "Dark":
		options.Theme = theme.AntDesign(theme.Dark())
	case "Zoom":
		options.UIScale = 1.25
	}
	r := ui.NewRunner(render, options)
	t.Cleanup(r.Close)
	if observe != nil {
		observe(r)
	}
	r.Attach(&hintWin{size: geom.Size{W: 1100, H: 640}})
	frame := func() {
		t.Helper()
		if err := r.Frame(); err != nil {
			t.Fatal(err)
		}
	}
	for range 3 {
		frame()
	}
	// Match the page driver: finish its asynchronous Request before sampling.
	var readyText string
	switch strings.SplitN(page.Name, "-", 2)[0] {
	case "ProDescriptions":
		// The trade code also appears in the static section, and edit
		// controls exist during loading. The memo is unique to the response.
		readyText = "按值类型渲染"
	case "ProListRequest":
		readyText = "#01"
	}
	if readyText != "" {
		for i := 0; !corehook.CoverageHasText(r, readyText); i++ {
			if i == 50 {
				t.Fatalf("%s request did not settle", page.Name)
			}
			time.Sleep(5 * time.Millisecond)
			frame()
		}
	}
	start := corehook.CoverageScrollTargets(r)
	if len(start) == 0 {
		return 0, 0, 0, nil, false
	}
	measure := corehook.MeasureScrollCoverage(r)
	painters = make(map[string]int)
	target := start[0]
	step := target.Step
	for i := range 8 {
		if !corehook.StepScrollCoverage(r, target.ID, step) {
			t.Fatalf("step %d could not scroll viewport %x", i+1, target.ID)
		}
		frame()
		targets := corehook.CoverageScrollTargets(r)
		at := slices.IndexFunc(targets, func(candidate corehook.CoverageScrollTarget) bool {
			return candidate.ID == target.ID &&
				(candidate.OffsetX != target.OffsetX || candidate.OffsetY != target.OffsetY)
		})
		if at < 0 {
			t.Fatalf("step %d did not change the painted offset of viewport %x", i+1, target.ID)
		}
		target = targets[at]
		step = geom.Pt(-step.X, -step.Y)
		a, b, moving, byPainter := measure()
		if a < 0 || b < 0 {
			t.Fatalf("invalid counts %d, %d", a, b)
		}
		layered += a
		fallback += b
		animating += moving
		for name, count := range byPainter {
			painters[name] += count
		}
	}
	return layered, fallback, animating, painters, true
}
