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
// The popup ratios measure inferred damage. The content denominator excludes
// shadow support, including its low-opacity outer pixels. Frames with explicit
// hints now use the recorded drawing to bound popup opening, moving and closing.
var perfDamageDebt = map[string]perfDebt{
	"Compact":       {Measured: "dirty 2.31×", Why: "field feedback redraws the overlapping compact controls and their outlines"},
	"Overlay":       {Measured: "dirty 2.68×", Why: "popup shadow extends past the content-area denominator"},
	"Popconfirm":    {Measured: "dirty 2.30×", Why: "popup shadow extends past the content-area denominator"},
	"Popover":       {Measured: "dirty 2.51×", Why: "popup shadow extends past the content-area denominator"},
	"Switch":        {Measured: "dirty 2.02× on Linux CI, 1.83× on macOS", Why: "the press halo around the thumb is fixed while the narrower Linux font shrinks the content area", ByPlatform: true},
	"TableDropdown": {Measured: "dirty 3.03×", Why: "the row-action popup shadow reaches beyond the trigger and popup content denominator"},
	"Tooltip":       {Measured: "dirty 3.57×", Why: "popup shadow extends past the content-area denominator"},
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
// Image/Interact exercises enlargement (96×64 into 240×160 at 2× scale).
// Large reductions use the box prefilter and are measured separately.
var perfTimeDebt = map[string]perfDebt{
	// Batch 4: the viewports build less work, but these scenarios still
	// inspect caller data or execute caller builders at collection scale.
	"AvatarGroup/Large100k": {Measured: "17.59ms (budget 231.75µs)", Why: "Body builds every avatar to count and fold them; Items with Max builds only the shown ones (LargeVersioned)"},
	"BubbleList/Large100k":  {Measured: "5.44ms (budget 633.55µs)", Why: "visible paragraphs reuse layout, but without DataVersion each frame still looks up all message keys and heights"},
	"Masonry/Large100k":     {Measured: "339.60µs (budget 106.56µs)", Why: "per-frame ItemHeight callback for each item"},
	"Transfer/Large100k":    {Measured: "280.41µs (budget 145.32µs)", Why: "scans current items for side membership and duplicate-key counts"},
	"TreeSelect/Large100k":  {Measured: "314.34µs (budget 30.84µs)", Why: "walks the live tree for the selection label and expanded row ranges"},
	"Tree/LargeVirtual100k": {Measured: "380.28µs (budget 151.20µs)", Why: "unversioned viewport still reads live child slices to count expanded rows"},
}
