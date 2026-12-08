package ui

// Performance debt: fixtures over a hard budget today, with the value
// measured and why. TestPerfDamage / TestPerfBudgets fail on a new
// overrun and on an entry that is within budget again (delete it then).

type perfDebt struct {
	Measured string // e.g. "3.1ms" or "dirty 4.2×"
	Why      string
	// ByPlatform marks a damage ratio that sits at the 2× line and lands
	// on either side of it with different platform fonts: the entry stays
	// while one platform is over, so a platform under the line passes.
	ByPlatform bool
}

// perfDamageDebt lists the interactions above 2× the visible content area.
// Measurements are from the batch 6 TestPerfDamage run.
var perfDamageDebt = map[string]perfDebt{
	"BreadcrumbItems":  {Measured: "dirty 32.53×", Why: "step ends with a forced settle frame without input or a scheduled transition"},
	"Compact":          {Measured: "dirty 2.31×", Why: "field feedback redraws the overlapping compact controls and their outlines"},
	"FloatButton":      {Measured: "dirty 9.34×", Why: "the open action tooltip and its shadow reach beyond the button"},
	"FloatButtonGroup": {Measured: "dirty 2.46×", Why: "the open action tooltip and its shadow reach beyond the button group"},
	"Image":            {Measured: "dirty 33.75×", Why: "image pixels may change in place, so the frame is drawn whole"},
	"Item":             {Measured: "dirty 11.64×", Why: "step ends with a forced settle frame without input or a scheduled transition"},
	"ItemGroup":        {Measured: "dirty 5.82×", Why: "step ends with a forced settle frame without input or a scheduled transition"},
	"Overlay":          {Measured: "dirty 66.58×", Why: "step ends with a forced settle frame without input or a scheduled transition"},
	"Popconfirm":       {Measured: "dirty 2.30×", Why: "popup shadow extends past the content-area denominator"},
	"Popover":          {Measured: "dirty 2.51×", Why: "popup shadow extends past the content-area denominator"},
	"Radio":            {Measured: "dirty 368.18×", Why: "step ends with a forced settle frame without input or a scheduled transition"},
	"Switch":           {Measured: "dirty 2.02× on Linux CI, 1.83× on macOS", Why: "the press halo around the thumb is fixed while the narrower Linux font shrinks the content area", ByPlatform: true},
	"Slider":           {Measured: "dirty 21.16×", Why: "step ends with a forced settle frame without input or a scheduled transition"},
	"SliderRange":      {Measured: "dirty 42.32×", Why: "step ends with a forced settle frame without input or a scheduled transition"},
	"TableDropdown":    {Measured: "dirty 93.94×", Why: "step ends with a forced settle frame without input or a scheduled transition"},
	"Tooltip":          {Measured: "dirty 3.57×", Why: "popup shadow extends past the content-area denominator"},
	"Upload":           {Measured: "dirty 10.35×", Why: "step ends with a forced settle frame without input or a scheduled transition"},
}

// perfTimeDebt is keyed by "Name/Scene". LogView's scenes are owned by
// perf/memory-logview: an overrun of one gets an entry with Why "owned by
// perf/memory-logview" instead of a fix on this branch (none is over its
// budget: the Task R1 baseline measured Mount, Interact and Large100k
// within).
//
// Task R1 baseline (merged tree 1969e04, adaptive perfTime, Apple M4,
// 1-min load < 6): the worse of 2 TestPerfBudgets runs (-p 1). A
// Large100k budget is min(4ms, 1.5 × Large1k) of the same run.
//
// Batch 3 V2: List, ProList and Conversations Large100k are NA (default
// non-virtual form, O(n) by design; perfNANonVirtual) and left this table;
// their LargeVirtual scenes are budgeted instead. Batch 3 V3: the same for
// ProTable, CellEditorTable and RowEditorTable. Batch 3 V4: Tree the same;
// its Height viewport is the LargeVirtual scene (in debt below). The
// c-class Large100k scenes (InfiniteScroll, Scroll, ScrollH, Tabs, Menu,
// CheckAll, CheckboxGroup, RadioGroup, ToggleGroup, InputTag, Segmented,
// Collapse, Descriptions, Timeline, Carousel, RichText, Markdown) are NA
// with an "unrealistic:" / "closure:" reason (virtualization proposal §5).
var perfTimeDebt = map[string]perfDebt{
	// Batch 4: the viewports build less work, but these scenarios still
	// inspect caller data or execute caller builders at collection scale.
	"AvatarGroup/Large100k": {Measured: "17.59ms (budget 231.75µs)", Why: "Body still builds all children to count and fold them"},
	"BubbleList/Large100k":  {Measured: "5.44ms (budget 633.55µs)", Why: "per-frame key callbacks and height lookups for message positions"},
	"Masonry/Large100k":     {Measured: "339.60µs (budget 106.56µs)", Why: "per-frame ItemHeight callback for each item"},
	"Transfer/Large100k":    {Measured: "280.41µs (budget 145.32µs)", Why: "scans current items for side membership and duplicate-key counts"},
	"TreeSelect/Large100k":  {Measured: "314.34µs (budget 30.84µs)", Why: "walks the live tree for the selection label and expanded row ranges"},
	"Tree/LargeVirtual100k": {Measured: "380.28µs (budget 151.20µs)", Why: "unversioned viewport still reads live child slices to count expanded rows"},
}
