// Package langs embeds the built-in language data of the code editor: Monaco
// Monarch grammars, language configurations and file associations, plus the
// four Monaco base themes.
//
// The JSON under data/ comes from monaco-editor@0.56.0. The handwritten/
// directory holds additional grammars and associations (see gen/README.md
// and NOTICE). Regular expressions in language configurations decode to
// RegexSpec.
//
// Experimental: this package's API may change in any 0.x release (see
// docs/release.md, "API 稳定性").
package langs

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"sync"
)

//go:embed data/*.json handwritten/*.json
var dataFS embed.FS

// Language is one registered language id with its grammar and configuration.
type Language struct {
	ID               string
	Extensions       []string
	Filenames        []string
	FilenamePatterns []string
	Aliases          []string
	MimeTypes        []string
	// FirstLine is a JavaScript regular expression source matched against the
	// first line of a file ("" when the language declares none).
	FirstLine string
	// Grammar is the Monarch language definition.
	Grammar json.RawMessage
	// Conf is the decoded subset of the language configuration.
	Conf Conf
	// ConfRaw is the full language configuration, verbatim from the export
	// (Monaco's LanguageConfiguration JSON, regular expressions as
	// {"$regex", "flags"}). It includes fields Conf does not model.
	ConfRaw json.RawMessage
}

// Conf is the subset of Monaco's LanguageConfiguration the editor uses.
type Conf struct {
	LineComment      string
	BlockComment     [2]string
	Brackets         [][2]string
	AutoClosingPairs []Pair
	SurroundingPairs []Pair
	WordPattern      *RegexSpec
	Indentation      struct{ Increase, Decrease, IndentNextLine, Unindented *RegexSpec }
	Folding          struct {
		OffSide    bool
		Start, End *RegexSpec
	}
	// OnEnterRules are the language's onEnterRules, in order (the first
	// rule whose patterns all match wins).
	OnEnterRules []OnEnterRule
	// AutoCloseBefore is the language's autoCloseBefore: the characters
	// before which a pair is auto-closed when the auto-closing options are
	// "languageDefined". Empty when the language sets none (Monaco then
	// uses its defaults); no built-in language sets it to "".
	AutoCloseBefore string
	// ColorizedBracketPairs is the language's colorizedBracketPairs, nil
	// when it sets none (Monaco then colorizes its brackets).
	ColorizedBracketPairs [][2]string
}

// OnEnterRule is one of Monaco's onEnterRules: when the text before the
// caret matches BeforeText and, when set, the text after it matches
// AfterText and the line above matches PreviousLineText, Enter applies
// Action.
type OnEnterRule struct {
	BeforeText, AfterText, PreviousLineText *RegexSpec
	Action                                  EnterAction
}

// EnterAction is what an onEnter rule does (Monaco's EnterAction). Indent
// is the IndentAction as a string: "none" (keep the indentation),
// "indent" (one level deeper), "indentOutdent" (an indented line for the
// caret and the rest on a line at the old indentation) or "outdent" (one
// level shallower). AppendText is appended after the new line's
// indentation; RemoveText removes that many characters from it.
type EnterAction struct {
	Indent     string
	AppendText string
	RemoveText int
}

// Monaco's IndentAction values in the exported JSON (an enum: 0..3).
var indentActions = [...]string{"none", "indent", "indentOutdent", "outdent"}

func (r *OnEnterRule) UnmarshalJSON(b []byte) error {
	var v struct {
		BeforeText       *RegexSpec `json:"beforeText"`
		AfterText        *RegexSpec `json:"afterText"`
		PreviousLineText *RegexSpec `json:"previousLineText"`
		Action           struct {
			IndentAction *int   `json:"indentAction"`
			AppendText   string `json:"appendText"`
			RemoveText   int    `json:"removeText"`
		} `json:"action"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return fmt.Errorf("onEnterRule: %w", err)
	}
	if v.BeforeText == nil {
		return errors.New(`onEnterRule: missing "beforeText"`)
	}
	a := v.Action
	if a.IndentAction == nil || *a.IndentAction < 0 || *a.IndentAction >= len(indentActions) {
		return errors.New("onEnterRule: bad indentAction")
	}
	*r = OnEnterRule{
		BeforeText:       v.BeforeText,
		AfterText:        v.AfterText,
		PreviousLineText: v.PreviousLineText,
		Action:           EnterAction{Indent: indentActions[*a.IndentAction], AppendText: a.AppendText, RemoveText: a.RemoveText},
	}
	return nil
}

// Pair is an auto-closing or surrounding pair. NotIn lists token scopes
// ("string", "comment") in which an auto-closing pair is not inserted.
type Pair struct {
	Open, Close string
	NotIn       []string
}

// RegexSpec is a JavaScript regular expression as exported from Monaco:
// JSON {"$regex": source, "flags": flags}.
type RegexSpec struct {
	Source, Flags string
}

func (r RegexSpec) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Source string `json:"$regex"`
		Flags  string `json:"flags"`
	}{r.Source, r.Flags})
}

func (r *RegexSpec) UnmarshalJSON(b []byte) error {
	var v struct {
		Source *string `json:"$regex"`
		Flags  string  `json:"flags"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return fmt.Errorf("regex: %w", err)
	}
	if v.Source == nil {
		return errors.New(`regex: missing "$regex"`)
	}
	*r = RegexSpec{Source: *v.Source, Flags: v.Flags}
	return nil
}

func (p *Pair) UnmarshalJSON(b []byte) error {
	var v struct {
		Open  string   `json:"open"`
		Close string   `json:"close"`
		NotIn []string `json:"notIn"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	*p = Pair{Open: v.Open, Close: v.Close, NotIn: v.NotIn}
	return nil
}

// jsonConf mirrors Monaco's LanguageConfiguration JSON shape.
type jsonConf struct {
	Comments *struct {
		LineComment  string    `json:"lineComment"`
		BlockComment [2]string `json:"blockComment"`
	} `json:"comments"`
	Brackets         [][2]string `json:"brackets"`
	AutoClosingPairs []Pair      `json:"autoClosingPairs"`
	SurroundingPairs []Pair      `json:"surroundingPairs"`
	WordPattern      *RegexSpec  `json:"wordPattern"`
	IndentationRules *struct {
		Increase       *RegexSpec `json:"increaseIndentPattern"`
		Decrease       *RegexSpec `json:"decreaseIndentPattern"`
		IndentNextLine *RegexSpec `json:"indentNextLinePattern"`
		Unindented     *RegexSpec `json:"unIndentedLinePattern"`
	} `json:"indentationRules"`
	Folding *struct {
		OffSide bool `json:"offSide"`
		Markers *struct {
			Start *RegexSpec `json:"start"`
			End   *RegexSpec `json:"end"`
		} `json:"markers"`
	} `json:"folding"`
	OnEnterRules          []json.RawMessage `json:"onEnterRules"`
	AutoCloseBefore       *string           `json:"autoCloseBefore"`
	ColorizedBracketPairs [][2]string       `json:"colorizedBracketPairs"`
}

func (c *Conf) UnmarshalJSON(b []byte) error {
	var j jsonConf
	if err := json.Unmarshal(b, &j); err != nil {
		return err
	}
	*c = Conf{
		Brackets:         j.Brackets,
		AutoClosingPairs: j.AutoClosingPairs,
		SurroundingPairs: j.SurroundingPairs,
		WordPattern:      j.WordPattern,

		ColorizedBracketPairs: j.ColorizedBracketPairs,
	}
	// A malformed onEnter rule is skipped, not the whole configuration
	// (Monaco ignores what it cannot use).
	for _, raw := range j.OnEnterRules {
		var r OnEnterRule
		if err := json.Unmarshal(raw, &r); err == nil {
			c.OnEnterRules = append(c.OnEnterRules, r)
		}
	}
	if j.AutoCloseBefore != nil {
		c.AutoCloseBefore = *j.AutoCloseBefore
	}
	if j.Comments != nil {
		c.LineComment = j.Comments.LineComment
		c.BlockComment = j.Comments.BlockComment
	}
	if r := j.IndentationRules; r != nil {
		c.Indentation.Increase = r.Increase
		c.Indentation.Decrease = r.Decrease
		c.Indentation.IndentNextLine = r.IndentNextLine
		c.Indentation.Unindented = r.Unindented
	}
	if f := j.Folding; f != nil {
		c.Folding.OffSide = f.OffSide
		if f.Markers != nil {
			c.Folding.Start = f.Markers.Start
			c.Folding.End = f.Markers.End
		}
	}
	return nil
}

// languageFile is the shape of a built-in grammar file.
type languageFile struct {
	RegistrationOrder int `json:"registrationOrder"`
	Registration      struct {
		ID               string   `json:"id"`
		Extensions       []string `json:"extensions"`
		Filenames        []string `json:"filenames"`
		FilenamePatterns []string `json:"filenamePatterns"`
		Aliases          []string `json:"aliases"`
		MimeTypes        []string `json:"mimetypes"`
		FirstLine        string   `json:"firstLine"`
	} `json:"registration"`
	Language json.RawMessage `json:"language"`
	Conf     json.RawMessage `json:"conf"`
}

const (
	themesFile       = "data/themes.json"
	associationsFile = "handwritten/associations.json"
)

type filenamePattern struct {
	language *Language
	regexp   *regexp.Regexp
	length   int
	fullPath bool
}

var (
	loadOnce   sync.Once
	languages  []*Language // sorted by ID
	byID       map[string]*Language
	byFilename map[string]*Language
	byExt      map[string]*Language
	patterns   []filenamePattern
	themes     map[string]json.RawMessage
)

// load parses the embedded data once. A decoding failure is a build defect.
func load() {
	loadOnce.Do(func() {
		readBuiltinJSON(themesFile, &themes)
		byID = make(map[string]*Language)
		byFilename = make(map[string]*Language)
		byExt = make(map[string]*Language)
		var order []*Language
		for _, dir := range []string{"data", "handwritten"} {
			entries, err := dataFS.ReadDir(dir)
			if err != nil {
				panic(err)
			}
			var files []languageFile
			for _, e := range entries {
				file := path.Join(dir, e.Name())
				if file == themesFile || file == associationsFile {
					continue
				}
				var f languageFile
				readBuiltinJSON(file, &f)
				if f.Registration.ID+".json" != e.Name() {
					panic(fmt.Sprintf("langs: %s declares id %q", file, f.Registration.ID))
				}
				files = append(files, f)
			}
			// Monaco files follow export order. Handwritten files follow
			// them in filename order, which is the order returned by ReadDir.
			sort.SliceStable(files, func(i, j int) bool { return files[i].RegistrationOrder < files[j].RegistrationOrder })
			for _, f := range files {
				r := f.Registration
				if byID[r.ID] != nil {
					panic(fmt.Sprintf("langs: duplicate language %q", r.ID))
				}
				var conf Conf
				if err := json.Unmarshal(f.Conf, &conf); err != nil {
					panic(fmt.Sprintf("langs: %s: conf: %v", r.ID, err))
				}
				l := &Language{
					ID:               r.ID,
					Extensions:       r.Extensions,
					Filenames:        r.Filenames,
					FilenamePatterns: r.FilenamePatterns,
					Aliases:          r.Aliases,
					MimeTypes:        r.MimeTypes,
					FirstLine:        r.FirstLine,
					Grammar:          f.Language,
					Conf:             conf,
					ConfRaw:          f.Conf,
				}
				order = append(order, l)
				byID[l.ID] = l
			}
		}

		var additions map[string]struct {
			Extensions       []string
			Filenames        []string
			FilenamePatterns []string
		}
		readBuiltinJSON(associationsFile, &additions)
		for id, extra := range additions {
			l := byID[id]
			if l == nil {
				panic(fmt.Sprintf("langs: %s: unknown language %q", associationsFile, id))
			}
			l.Extensions = append(l.Extensions, extra.Extensions...)
			l.Filenames = append(l.Filenames, extra.Filenames...)
			l.FilenamePatterns = append(l.FilenamePatterns, extra.FilenamePatterns...)
		}

		// Later registrations win identical filenames and extensions.
		for _, l := range order {
			for _, name := range l.Filenames {
				byFilename[strings.ToLower(name)] = l
			}
			for _, ext := range l.Extensions {
				if !strings.HasPrefix(ext, ".") {
					panic(fmt.Sprintf("langs: %s: extension %q has no leading dot", l.ID, ext))
				}
				byExt[strings.ToLower(ext)] = l
			}
		}
		// Equal-length patterns keep reverse registration order.
		for i := len(order) - 1; i >= 0; i-- {
			l := order[i]
			for _, glob := range l.FilenamePatterns {
				if re := globRegexp(glob); re != nil {
					patterns = append(patterns, filenamePattern{l, re, len(glob), strings.Contains(glob, "/")})
				}
			}
		}
		sort.SliceStable(patterns, func(i, j int) bool { return patterns[i].length > patterns[j].length })
		languages = order
		sort.Slice(languages, func(i, j int) bool { return languages[i].ID < languages[j].ID })
	})
}

func readBuiltinJSON(name string, dst any) {
	raw, err := dataFS.ReadFile(name)
	if err == nil {
		err = json.Unmarshal(raw, dst)
	}
	if err != nil {
		panic(fmt.Sprintf("langs: %s: %v", name, err))
	}
}

// Builtin returns all built-in languages sorted by ID. The slice and its
// elements are shared; callers must not modify them.
func Builtin() []*Language {
	load()
	return languages
}

// ByID returns the built-in language with the given id, or nil.
func ByID(id string) *Language {
	load()
	return byID[id]
}

// BaseThemes returns Monaco's base themes "vs", "vs-dark", "hc-black" and
// "hc-light", each as JSON {base, inherit, rules, colors}. The map is shared;
// callers must not modify it.
func BaseThemes() map[string]json.RawMessage {
	load()
	return themes
}

// ForFilename returns the language associated with a file name or path, or
// nil. It follows Monaco's association rules: the path is compared
// case-insensitively; an exact file name match beats a filename pattern,
// which beats an extension; among patterns and extensions the longest match
// wins; remaining ties go to the language registered last.
func ForFilename(name string) *Language {
	load()
	p := strings.ToLower(strings.ReplaceAll(name, `\`, "/"))
	base := path.Base(p)
	if p == "" || base == "/" || base == "." {
		return nil
	}
	if l := byFilename[base]; l != nil {
		return l
	}
	for _, pat := range patterns {
		target := base
		if pat.fullPath {
			target = p
		}
		if pat.regexp.MatchString(target) {
			return pat.language
		}
	}
	// Start with the longest possible extension (e.g. ".eslintrc.json").
	for i := strings.IndexByte(base, '.'); i >= 0; i = strings.IndexByte(base, '.') {
		base = base[i:]
		if l := byExt[base]; l != nil {
			return l
		}
		base = base[1:]
	}
	return nil
}

// globRegexp compiles the glob syntax Monaco/VS Code accepts in
// filenamePatterns (*, ?, **, {a,b}, [...]) into a case-insensitive regexp.
// It returns nil for a pattern it cannot translate.
func globRegexp(glob string) *regexp.Regexp {
	var b strings.Builder
	b.WriteString(`(?i)^`)
	inGroup := 0
	for i := 0; i < len(glob); i++ {
		c := glob[i]
		switch c {
		case '*':
			if i+1 < len(glob) && glob[i+1] == '*' {
				i++
				if i+1 < len(glob) && glob[i+1] == '/' {
					i++
					b.WriteString(`(?:.*/)?`) // "**/" matches zero or more directories
				} else {
					b.WriteString(`.*`)
				}
			} else {
				b.WriteString(`[^/]*`)
			}
		case '?':
			b.WriteString(`[^/]`)
		case '{':
			inGroup++
			b.WriteString(`(?:`)
		case '}':
			if inGroup == 0 {
				b.WriteString(`\}`)
				continue
			}
			inGroup--
			b.WriteString(`)`)
		case ',':
			if inGroup > 0 {
				b.WriteString(`|`)
			} else {
				b.WriteString(`,`)
			}
		case '[':
			end := strings.IndexByte(glob[i+1:], ']')
			if end < 0 {
				b.WriteString(`\[`)
				continue
			}
			class := glob[i+1 : i+1+end]
			if strings.HasPrefix(class, "!") {
				class = "^" + class[1:]
			}
			b.WriteString("[" + class + "]")
			i += end + 1
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	if inGroup != 0 {
		return nil
	}
	b.WriteString(`$`)
	re, err := regexp.Compile(b.String())
	if err != nil {
		return nil
	}
	return re
}
