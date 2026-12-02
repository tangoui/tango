package monarch

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui/editor/langs"
)

func TestHandwrittenGrammars(t *testing.T) {
	reg := NewRegistry()
	raw, err := os.ReadFile("../langs/testdata/handwritten.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases map[string]struct {
		Sample string
		Scopes []string
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for id, tt := range cases {
		t.Run(id, func(t *testing.T) {
			lx, err := reg.Lexer(id)
			if err != nil {
				t.Fatal(err)
			}
			errorsBefore, panicsBefore, _ := Stats()
			var scopes []string
			state := lx.Initial()
			for _, line := range strings.Split(tt.Sample, "\n") {
				var tokens []Token
				var info LineInfo
				tokens, state, info = lx.TokenizeLineInfo(line, state, nil)
				if info.Degraded {
					t.Errorf("degraded on %q", line)
				}
				for _, tok := range tokens {
					scopes = append(scopes, tok.Type)
				}
			}
			for _, want := range tt.Scopes {
				if !slices.ContainsFunc(scopes, func(got string) bool {
					return got == want || strings.HasPrefix(got, want+".")
				}) {
					t.Errorf("missing %q in %v", want, scopes)
				}
			}
			errorsAfter, panicsAfter, _ := Stats()
			if errorsAfter != errorsBefore || panicsAfter != panicsBefore {
				t.Error("sample triggered a tokenizer runtime error")
			}
		})
	}
}

func TestJSONPropertyScopes(t *testing.T) {
	lx, err := NewRegistry().Lexer("jsonc")
	if err != nil {
		t.Fatal(err)
	}
	state := lx.Initial()
	for _, tc := range []struct{ line, text, scope string }{
		{`  {"na\"me"`, `"na\"me"`, "string.key.json"},
		{`   /* separated */ : [`, "/* separated */", "comment.json"},
		{`     "first", {`, `"first"`, "string.value.json"},
		{`       "same": "same",`, `"same"`, "string.key.json"},
		{`       "value": "same",`, `"same"`, "string.value.json"},
		{`     }, "last",`, `"last"`, "string.value.json"},
		{`   ], "enabled": true}`, `"enabled"`, "string.key.json"},
	} {
		var tokens []Token
		tokens, state = lx.TokenizeLine(tc.line, state, nil)
		assertScopeAt(t, tokens, tc.line, tc.text, tc.scope)
	}
}

func TestJSONEditingConfiguration(t *testing.T) {
	for _, id := range []string{"json", "jsonc", "json5"} {
		l := langs.ByID(id)
		if l == nil {
			t.Errorf("missing %s", id)
			continue
		}
		c := l.Conf
		if !slices.Equal(c.Brackets, [][2]string{{"{", "}"}, {"[", "]"}}) ||
			len(c.AutoClosingPairs) < 3 || len(c.SurroundingPairs) < 3 {
			t.Errorf("%s brackets or quote pairs: %+v", id, c)
		}
		if c.LineComment != "//" || c.BlockComment != [2]string{"/*", "*/"} || c.Folding.Start == nil || c.Folding.End == nil {
			t.Errorf("%s comments or folding configuration: %+v", id, c)
		}
	}
}

func TestHandwrittenMultilineScopes(t *testing.T) {
	type lineScope struct{ line, text, scope string }
	for _, tt := range []struct {
		id    string
		lines []lineScope
	}{
		{"json5", []lineScope{
			{"{é: 'tango\\", "é", "string.key.json"},
			{"editor', next: +.5,}", "editor'", "string.value.json"},
		}},
		{"toml", []lineScope{
			{"name = \"\"\"tango", "tango", "string.toml"},
			{"editor\"\"\" # tool", "# tool", "comment.toml"},
			{"  [[package.targets]]", "[[package.targets]]", "metatag.toml"},
		}},
		{"makefile", []lineScope{
			{"build:", "build", "type.makefile"},
			{"\tcc $(FLAGS) \\", "$(FLAGS)", "variable.makefile"},
			{"\t  -o \"$@\"", "\"$@\"", "string.makefile"},
			{"  VERSION = 2", "VERSION", "variable.makefile"},
		}},
		{"cmake", []lineScope{
			{"#[=[ a comment", "a comment", "comment.cmake"},
			{"]] still comment", "still comment", "comment.cmake"},
			{"]=] set(NAME [[literal", "set", "keyword.cmake"},
			{"]==] still literal", "still literal", "string.cmake"},
			{"]])", ")", "delimiter.cmake"},
		}},
		{"csv", []lineScope{
			{"1,\"multi", "multi", "string.csv"},
			{"line\",42", "42", "number.csv"},
		}},
	} {
		t.Run(tt.id, func(t *testing.T) {
			lx := mustLexer(t, tt.id)
			state := lx.Initial()
			for _, line := range tt.lines {
				var tokens []Token
				tokens, state = lx.TokenizeLine(line.line, state, nil)
				assertScopeAt(t, tokens, line.line, line.text, line.scope)
			}
			if state != lx.Initial() {
				t.Error("tokenizer did not return to its initial state")
			}
		})
	}
}

func assertScopeAt(t *testing.T, tokens []Token, line, text, want string) {
	t.Helper()
	pos := strings.Index(line, text)
	token := -1
	for i, tok := range tokens {
		if tok.ByteStart > pos {
			break
		}
		token = i
	}
	if token < 0 || tokens[token].Type != want {
		t.Errorf("%q at %q: want %s, got %v", line, text, want, tokens)
	}
}
