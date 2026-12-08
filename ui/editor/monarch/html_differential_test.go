package monarch

import (
	"encoding/base64"
	"encoding/json"
	"math/rand/v2"
	"os"
	"strings"
	"testing"
)

// A same-input stream from old/new fixed binaries pins observable states and
// tokens, including script/style MIME switches and malformed continuations.
func TestHTMLDifferentialDump(t *testing.T) {
	output := os.Getenv("TANGO_HTML_TEST_DUMP")
	if output == "" {
		t.Skip("differential output not requested")
	}
	f, err := os.Create(output)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	reg := NewRegistry()
	cases := [][]string{
		{`<!DOCTYPE html>`, `<DIV a="x" B='y'>é😀</DIV>`},
		{`<!-- open`, `x-y--`, `-->tail`},
		{`<script`, `type="module">const x = 1;`, `</script>`},
		{`<script type='application/json'>`, `{"x":1}`, `</script>`},
		{`<style type="text/css">.a{color:red}</style>`},
		{`<script type="unknown/thing">`, `x`, `</script>`},
		{`<scripture>`, `</script>`},
		{`<x:a/>`, `<script />`, `<style/>`, `<x:a:b q="x">`},
		{`<div a="unfinished`, `next 'value'>`, `</div>`},
	}
	parts := []string{"<", ">", "/", "div", "SCRIPT", "style", "type", "=", " ", "\t", "'", "\"", "-", ":", "_", "a0", "<!--", "-->", "é", "😀", "\xff", "&amp;", "text/css", "module", "</script", "</style"}
	var seed uint32 = 1947
	for n := 0; n < 4000; n++ {
		line := ""
		for range n % 16 {
			seed = seed*1664525 + 1013904223
			line += parts[int(seed>>8)%len(parts)]
		}
		if n%31 == 0 {
			line += strings.Repeat(" a='b'", 100)
		}
		cases = append(cases, []string{line, "tail </script></style> -->", "<div a='1'>end</div>"})
	}
	for _, id := range []string{"html", "css", "javascript"} {
		lx, err := reg.Lexer(id)
		if err != nil {
			t.Fatal(err)
		}
		inputs := generatedWebCases(id)
		if id == "html" {
			inputs = append(cases, inputs...)
		}
		for ci, lines := range inputs {
			state := lx.Initial()
			for li, line := range lines {
				tokens, next, info := lx.TokenizeLineInfo(line, state, []Token{{Start: 9, ByteStart: 9, Type: "prefix"}})
				if err := enc.Encode(struct {
					Language   string
					Case, Line int
					Input      string // base64 preserves invalid UTF-8 in the evidence
					Tokens     []Token
					State      State
					Info       LineInfo
				}{id, ci, li, base64.StdEncoding.EncodeToString([]byte(line)), tokens, next, info}); err != nil {
					t.Fatal(err)
				}
				state = next
			}
		}
	}
}

func generatedWebCases(id string) [][]string {
	var fragments []string
	var continuations [][2]string
	var long string
	switch id {
	case "html":
		fragments = []string{`<x-y:z `, `<ScRiPt type='module'>`, `<style>`, `<!--`, `-->`, `<sCripture>`, `</script>`, `</STYLE>`, `<foo a="`, `&amp;`, `/>`, `:'`, "<x:\u017f >", "\u00a0/>"}
		continuations = [][2]string{{`<x a="`, `tail"/>`}, {`<!--`, `-->`}, {`<script>/*`, `</script><style>/*`}, {`<style>/*`, `</style><script>/*`}}
		long = "é😀\xff"
	case "css":
		fragments = []string{`.x {`, `#a:hover`, `--x:`, `url("`, `@media`, `calc(1px + 2%)`, `/*`, `*/`, `!important`, `}`, `"\\`, `rgb(2,3,4)`, `\31 00`}
		continuations = [][2]string{{`.a { content: "`, `z"; }`}, {`/*`, `*/`}, {`@supports (display: grid) {`, `.x { color: red } }`}}
		long = "/*" + strings.Repeat("x", MaxLineLength) + "é😀\xff*/"
	case "javascript":
		fragments = []string{"`a${{", `let x = `, `x?.a ?? 1`, `/[/]/gi`, `/*`, `*/`, `//`, `0x1ffn`, `return`, `++`, `x=>`, `'\`, `})`, `\u{124}`}
		continuations = [][2]string{{"`begin ${", "}end`"}, {`/*`, `*/`}, {`const s = "\`, `tail";`}}
		long = "//" + strings.Repeat("x", MaxLineLength) + "é😀\xff"
	}
	if id == "html" {
		long = strings.Repeat(long, MaxLineLength/3+1)
	}
	rng := rand.New(rand.NewPCG(2147, 7913))
	cases := make([][]string, 2000)
	for i := range cases {
		var body strings.Builder
		for range 1 + rng.IntN(12) {
			body.WriteString(fragments[rng.IntN(len(fragments))])
			body.WriteString([]string{"", " ", "é😀", "\xff", "\t"}[rng.IntN(5)])
		}
		pair := continuations[i%len(continuations)]
		middle := body.String()
		if i%211 == 0 {
			middle = long
		}
		cases[i] = []string{pair[0], middle, pair[1], "</script></style> */ }"}
	}
	return cases
}
