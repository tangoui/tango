package doccheck

import (
	"bytes"
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Explanations for host-level invalidations and external wakeups.
var invalidateAllowed = map[string]string{
	"examples/duplex/panel.go":                   "Wake the host to drain coalesced bridge messages.",
	"examples/editor-demo/lifecycle_test.go":     "Flush the fake host canvas for the initial frame.",
	"examples/editor-demo/main.go":               "Request host frames for injected input and external diff highlighting.",
	"examples/editor-demo/highlight.go":          "Wake the editor after the background highlighter finishes.",
	"examples/inputmethod/candidates.go":         "Redraw the native candidate panel after the host shows it.",
	"examples/inputmethod/about.go":              "Redraw the native about panel after the host shows it.",
	"examples/macoslite-counter/main.go":         "The macoslite canvas uses a native host redraw callback.",
	"examples/macoslite-counter/counter_test.go": "Record native host redraw requests in the fake canvas.",
	"examples/terminal/main.go":                  "Drive host frames for injected terminal benchmark events.",
	"examples/ui-gallery/closure_scope_test.go":  "Force a host rebuild for comparison with retained scopes.",
	"examples/ui-gallery/hover_sweep_test.go":    "Force a full host frame to compare pixels after hover.",
	"examples/ui-gallery/damage_verify_test.go":  "Implement the test window host redraw hook.",
	"examples/webview-embed/smoke.go":            "Wake the host after the smoke driver injects WebView actions.",
	"examples/webview-overlay/main.go":           "Rebuild after the host changes native WebView layer order.",
	"skills/tango/references/ui-native.md":       "Explains the explicit host-level rebuild API.",
	"skills/tango/references/pitfalls.md":        "Explains the explicit host-level rebuild API.",
	"site/guide/ui.md":                           "Describes an explicit host-level change.",
	"site/en/guide/ui.md":                        "Describes an explicit host-level change.",
	"site/guide/migrate-v1.md":                   "Shows an explicit host-level change from Runner.Post.",
	"site/en/guide/migrate-v1.md":                "Shows an explicit host-level change from Runner.Post.",
	"site/tools/playground/main_js.go":           "Browser host surface requests frames for native host events.",
}

var removedPatterns = []struct {
	name string
	re   *regexp.Regexp
}{
	{"ui.State", regexp.MustCompile(`\bui\.State\b`)},
	{"DataVersion", regexp.MustCompile(`\bDataVersion\s*\(`)},
	{"AppendFrom", regexp.MustCompile(`\bAppendFrom\s*\(`)},
	{"Invalidator", regexp.MustCompile(`\.Invalidator\s*\(`)},
}

// The constructors and chain methods below have Signal parameters. Ordinary
// pointers accepted by JSONViewValue, FormList and the editor-table helpers
// remain valid. Find calls by name, then examine their top-level arguments.
var bindingCalls = []struct {
	name string
	re   *regexp.Regexp
}{
	{"pointer binding", regexp.MustCompile(`\b(?:ui|mobile)\.(?:` +
		`AutoComplete|Calendar|Cascader|CascaderPanel|CheckAll|CheckCard|CheckableTag|CheckableTagGroup|Checkbox|CheckboxGroup|` +
		`Collapse|CollapsibleSider|ColorPicker|ColorPickerGradient|ColorPickerPanel|ColorPickerPanelGradient|Conversations|` +
		`DatePicker|DatePickerPanel|DateTimePicker|Drawer|DrawerForm|HotkeyInput|ImageOf|Input|InputNumber|InputTag|JSONViewOf|` +
		`MarkdownEditor|Match|Mentions|Menu|Modal|ModalForm|MultiDatePicker|MultiSelect|NotificationCenter|OTP|Pagination|` +
		`ProSettingsProvider|RadioGroup|RangePicker|Rate|RulesOf|Search|Segmented|Select|Sender|SettingDrawer|Slider|SliderRange|` +
		`Switch|SwitchValue|Tabs|TextArea|TimePanel|TimePicker|TimeRangePicker|TimeSelect|Toggle|ToggleGroup|TopNavHeader|` +
		`Tour|Transfer|TreeSelect|TreeSelectOf|Upload|VirtualSelect|VirtualSelectOf|` +
		`ActionSheet|CascadePickerView|DatePickerView|Dialog|InfiniteList|Picker|PickerView|Popup|PullToRefresh|SearchBar|` +
		`Stepper|Swiper|TabBar|Toast)(?:\[[^\n]+?\])?\s*\(|\bmobile\.Field\s*\(`)},
	{"pointer binding method", regexp.MustCompile(`\b(?:` +
		`Selection|SelectedKeys|Sort|MultiSort|Filters|ExpandedKeys|TreeOpenKeys|EditableRows|ColumnState|Pagination|` +
		`ServerPagination|CurrentRowKey|Attachments|Multiple|Range|Value|Search|Current|Open|Expanded|Selected|Checkable|` +
		`OpenKeys|Check|Radio|Values|Mode|Collapsed|Tabs|Feedback|Editable|Expandable|Fullscreen|BindSize|Clickable|Query|` +
		`DataSource|StringMode|Empty|SizeChanger|ColumnsState|Wrap|Follow|Rules)\s*\(`)},
}

// addressArgument checks the arguments of a call beginning at its opening
// parenthesis. Pointer expressions in callback bodies and composite literals
// are not argument bindings.
func addressArgument(source []byte) bool {
	var s scanner.Scanner
	file := token.NewFileSet().AddFile("", -1, len(source))
	s.Init(file, source, func(token.Position, string) {}, 0)
	depth := 0
	previous := token.ILLEGAL
	for {
		_, tok, _ := s.Scan()
		switch tok {
		case token.EOF:
			return false
		case token.LPAREN, token.LBRACK, token.LBRACE:
			depth++
		case token.RPAREN, token.RBRACK, token.RBRACE:
			depth--
			if depth <= 0 {
				return false
			}
		case token.AND:
			if depth == 1 && (previous == token.LPAREN || previous == token.COMMA) {
				_, next, _ := s.Scan()
				return next == token.IDENT
			}
		}
		previous = tok
	}
}

// Match the opening call in the complete file so the argument scanner can
// follow newlines. Keep the opening line for reports and legacy exemptions.
func bindingLines(source []byte, re *regexp.Regexp) []int {
	var lines []int
	line, start := 1, 0
	for _, loc := range re.FindAllIndex(source, -1) {
		if addressArgument(source[loc[1]-1:]) {
			line += bytes.Count(source[start:loc[0]], []byte{'\n'})
			start = loc[0]
			lines = append(lines, line)
		}
	}
	return lines
}

var invalidation = regexp.MustCompile(`\.Invalidate\b|\bInvalidate\s*\(\s*\)`)

func rootDir(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// Walk authored sources. The generated VitePress API, gallery and playground
// outputs are checked via their sources and excluded from this traversal.
func walkSources(t *testing.T, visit func(string, []byte)) {
	t.Helper()
	root := rootDir(t)
	for _, dir := range []string{"site", "skills", "cmd/tan/templates", "examples"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if entry.IsDir() {
				switch entry.Name() {
				case "node_modules", "dist", "build", ".vitepress", ".playground", "_gen":
					return filepath.SkipDir
				}
				switch rel {
				case "site/reference/api", "site/components/catalog", "site/public/gallery":
					return filepath.SkipDir
				}
				return nil
			}
			if rel == "site/components/screenshots.md" || rel == "site/reference/_cli-flags.md" {
				return nil
			}
			switch filepath.Ext(path) {
			case ".md", ".go", ".tmpl":
				contents, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				visit(rel, contents)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func legacyPage(path string) bool {
	return path == "site/guide/migrate-v1.md" || path == "site/en/guide/migrate-v1.md"
}

func TestNoRemovedAPIs(t *testing.T) {
	seen := map[string]bool{}
	walkSources(t, func(path string, contents []byte) {
		legacyLines := make(map[int]bool)
		if filepath.Ext(path) == ".md" {
			if !legacyPage(path) && strings.Contains(string(contents), "<!-- legacy -->") {
				t.Errorf("%s\tlegacy marker outside migration guide", path)
			}
			for _, block := range ExtractGoBlocks(contents) {
				if block.Mode != "legacy" {
					continue
				}
				if !legacyPage(path) {
					t.Errorf("%s:%d\tlegacy marker outside migration guide", path, block.Line)
					continue
				}
				for n := 1; n <= strings.Count(block.Code, "\n"); n++ {
					legacyLines[block.Line+n] = true
				}
			}
		}
		lines := strings.Split(string(contents), "\n")
		for _, pattern := range bindingCalls {
			for _, n := range bindingLines(contents, pattern.re) {
				if !legacyLines[n] {
					t.Errorf("%s:%d\t%s\t%s", path, n, pattern.name, strings.TrimSpace(lines[n-1]))
				}
			}
		}
		for i, line := range lines {
			if legacyLines[i+1] {
				continue
			}
			for _, pattern := range removedPatterns {
				if pattern.re.MatchString(line) {
					t.Errorf("%s:%d\t%s\t%s", path, i+1, pattern.name, strings.TrimSpace(line))
				}
			}
			if invalidation.MatchString(line) {
				seen[path] = true
				if strings.TrimSpace(invalidateAllowed[path]) != "" {
					continue
				}
				t.Errorf("%s:%d\tInvalidate\t%s", path, i+1, strings.TrimSpace(line))
			}
		}
	})
	for path := range invalidateAllowed {
		if !seen[path] {
			t.Errorf("%s: unused host redraw exemption", path)
		}
	}
}

func TestRemovedBindingPatterns(t *testing.T) {
	for _, tc := range []struct {
		line string
		want bool
	}{
		{"ui.Input(c,\n &name)", true},
		{"table.Pagination(page,\n &size)", true},
		{`ui.Input(c, &name)`, true},
		{`ui.Checkbox(c, "Enable", &prefs.Enabled)`, true},
		{`ui.Match(&password, "required")`, true},
		{`ui.Table(c, cols, n).Pagination(page, &size)`, true},
		{`Check(key, &checked)`, true},
		{`ui.SliderRange(c, lo, &hi, 0, 10)`, true},
		{`ui.Field(form, func(p *profile) *string { return &p.Name })`, false},
		{`ui.JSONViewValue(c, &record)`, false},
		{`ui.EditableProTable(c, cols, &rows)`, false},
		{`ui.Input(c, name)`, false},
		{`ui.Input(c, name).OnChange(func() { use(&other) })`, false},
	} {
		t.Run(tc.line, func(t *testing.T) {
			found := false
			for _, pattern := range bindingCalls {
				if len(bindingLines([]byte(tc.line), pattern.re)) > 0 {
					found = true
					break
				}
			}
			if found != tc.want {
				t.Errorf("scan found=%v, want %v", found, tc.want)
			}
		})
	}
}
