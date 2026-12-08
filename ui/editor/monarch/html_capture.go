package monarch

import "strings"

// These plans recognize exact, case-insensitive HTML rule sources. The
// runtime keeps the RE2 matcher for Unicode and invalid UTF-8 segments.
type htmlCaptureKind uint8

const (
	htmlOpenTag htmlCaptureKind = iota + 1
	htmlCloseTag
	htmlSelfClosingTag
	htmlOpenScript
	htmlOpenStyle
	htmlCloseScript
	htmlCloseStyle
	htmlDoubleQuote
	htmlSingleQuote
)

func htmlCaptureFor(source string) htmlCaptureKind {
	switch source {
	case `(<)((?:[\w\-]+:)?[\w\-]+)`:
		return htmlOpenTag
	case `(<\/)((?:[\w\-]+:)?[\w\-]+)`:
		return htmlCloseTag
	case `(<)((?:[\w\-]+:)?[\w\-]+)(\s*)(\/>)`:
		return htmlSelfClosingTag
	case "(<)(script)":
		return htmlOpenScript
	case "(<)(style)":
		return htmlOpenStyle
	case `(<\/)(script\s*)(>)`:
		return htmlCloseScript
	case `(<\/)(style\s*)(>)`:
		return htmlCloseStyle
	case `"([^"]*)"`:
		return htmlDoubleQuote
	case `'([^']*)'`:
		return htmlSingleQuote
	}
	return 0
}

func htmlASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func (kind htmlCaptureKind) reject(s string) bool {
	if len(s) == 0 {
		return true
	}
	switch kind {
	case htmlDoubleQuote:
		return s[0] != '"'
	case htmlSingleQuote:
		return s[0] != '\''
	default:
		return s[0] != '<'
	}
}

func (kind htmlCaptureKind) match(s string, dst []int) []int {
	if kind == htmlDoubleQuote || kind == htmlSingleQuote {
		quote := byte('"')
		if kind == htmlSingleQuote {
			quote = '\''
		}
		if end := strings.IndexByte(s[1:], quote); end >= 0 {
			return append(dst, 0, end+2, 1, end+1)
		}
		return nil
	}
	start := 1
	switch kind {
	case htmlCloseTag, htmlCloseScript, htmlCloseStyle:
		if len(s) < 2 || s[1] != '/' {
			return nil
		}
		start = 2
	}
	switch kind {
	case htmlOpenScript, htmlOpenStyle, htmlCloseScript, htmlCloseStyle:
		name := "script"
		if kind == htmlOpenStyle || kind == htmlCloseStyle {
			name = "style"
		}
		end := start + len(name)
		if len(s) < end || !strings.EqualFold(s[start:end], name) {
			return nil
		}
		if start == 1 {
			return append(dst, 0, end, 0, start, start, end)
		}
		end = htmlSpaceEnd(s, end)
		if end < len(s) && s[end] == '>' {
			return append(dst, 0, end+1, 0, start, start, end, end, end+1)
		}
		return nil
	}
	end := htmlTagWordEnd(s, start)
	if end == start {
		return nil
	}
	if end < len(s) && s[end] == ':' {
		if nameEnd := htmlTagWordEnd(s, end+1); nameEnd > end+1 {
			end = nameEnd
		}
	}
	if kind != htmlSelfClosingTag {
		return append(dst, 0, end, 0, start, start, end)
	}
	spaceEnd := htmlSpaceEnd(s, end)
	if strings.HasPrefix(s[spaceEnd:], "/>") {
		return append(dst, 0, spaceEnd+2, 0, start, start, end, end, spaceEnd, spaceEnd, spaceEnd+2)
	}
	return nil
}

func htmlTagWordEnd(s string, pos int) int {
	for pos < len(s) && (isWordByte(s[pos]) || s[pos] == '-') {
		pos++
	}
	return pos
}

func htmlSpaceEnd(s string, pos int) int {
	for pos < len(s) && (s[pos] == ' ' || s[pos] >= '\t' && s[pos] <= '\r') {
		pos++
	}
	return pos
}
