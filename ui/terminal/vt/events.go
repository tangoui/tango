package vt

import (
	"bytes"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// EventKind identifies a terminal event reported during Write.
type EventKind uint8

const (
	EventBell EventKind = iota + 1
	EventPromptStart
	EventCommandInput
	EventCommandStart
	EventCommandEnd
	EventCommandLine
	EventDirectory
	EventNotification
)

// Directory is the directory last reported by the program. URI and Host are
// empty for a plain path reported through VS Code shell integration.
type Directory struct {
	URI, Host, Path string
}

// Event describes one control sequence. OSC 633 E reports EventCommandLine
// separately, in stream order. Command boundaries are reported independently,
// including unmatched starts and ends. An application can time a command.
type Event struct {
	Kind        EventKind
	Directory   Directory
	Title, Body string
	CommandLine string
	ExitCode    int
	HasExitCode bool
}

// PromptMark is a prompt start in the retained primary buffer. Row counts from
// the oldest retained row and Column counts from the left edge.
type PromptMark struct {
	Row, Column int
}

// WorkingDirectory returns the most recently reported directory.
func (t *Terminal) WorkingDirectory() Directory { return t.directory }

// PromptMarks copies primary-buffer prompt marks in row and column order.
func (t *Terminal) PromptMarks() []PromptMark {
	var marks []PromptMark
	for row := range t.primary.sbLen + t.primary.rows {
		for _, col := range t.primary.at(row).promptColumns() {
			marks = append(marks, PromptMark{Row: row, Column: col})
		}
	}
	return marks
}

func (l *Line) addPrompt(col int) {
	if l.prompts == nil {
		l.prompts = &linePromptMarks{}
	}
	if i, found := slices.BinarySearch(l.prompts.columns, col); !found {
		l.prompts.columns = slices.Insert(l.prompts.columns, i, col)
	}
}

func (l *Line) promptColumns() []int {
	if l.prompts == nil {
		return nil
	}
	return l.prompts.columns
}

func (t *Terminal) osc(data []byte) {
	cmd, rest, ok := bytes.Cut(data, []byte(";"))
	if !ok && string(cmd) != "104" && string(cmd) != "110" && string(cmd) != "111" && string(cmd) != "112" {
		return
	}
	switch string(cmd) {
	case "0", "2":
		t.title = boundedOSCText(rest, true)
	case "4", "10", "11", "12", "104", "110", "111", "112":
		t.oscColors(string(cmd), rest)
	case "7":
		t.oscDirectory(rest)
	case "8":
		t.setLink(rest)
	case "9":
		if t.onEvent != nil && !bytes.HasPrefix(rest, []byte("4;")) {
			t.onEvent(Event{Kind: EventNotification, Body: boundedOSCText(rest, true)})
		}
	case "52":
		t.oscClipboard(rest)
	case "133", "633":
		t.oscShellIntegration(rest, string(cmd) == "633")
	case "777":
		if t.onEvent == nil {
			return
		}
		if content, ok := bytes.CutPrefix(rest, []byte("notify;")); ok {
			if title, body, ok := bytes.Cut(content, []byte(";")); ok {
				t.onEvent(Event{Kind: EventNotification, Title: boundedOSCText(title, true), Body: boundedOSCText(body, true)})
			}
		}
	}
}

func (t *Terminal) oscDirectory(rest []byte) {
	if len(rest) > maxTitle || !utf8.Valid(rest) {
		return
	}
	u, err := url.Parse(string(rest))
	if err != nil || u.Scheme != "file" || u.Opaque != "" || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || bytes.IndexByte(rest, '#') >= 0 ||
		!strings.HasPrefix(u.Path, "/") || strings.ContainsFunc(u.Path, unicode.IsControl) ||
		strings.ContainsFunc(u.Host, unicode.IsControl) || !utf8.ValidString(u.Path) {
		return
	}
	t.setDirectory(Directory{URI: string(rest), Host: u.Hostname(), Path: u.Path})
}

func (t *Terminal) setDirectory(dir Directory) {
	t.directory = dir
	if t.onEvent != nil {
		t.onEvent(Event{Kind: EventDirectory, Directory: dir})
	}
}

func (t *Terminal) oscShellIntegration(data []byte, vscode bool) {
	tag, rest, _ := bytes.Cut(data, []byte(";"))
	if len(tag) != 1 {
		return
	}
	if tag[0] == 'A' && t.s == t.primary {
		t.s.Line(t.cy).addPrompt(t.cx)
	}
	if vscode && tag[0] == 'P' {
		if path, ok := bytes.CutPrefix(rest, []byte("Cwd=")); ok {
			path, _, _ = bytes.Cut(path, []byte(";"))
			decoded := decodeShellField(path)
			if len(decoded) > 0 && len(decoded) <= maxTitle && utf8.Valid(decoded) &&
				!strings.ContainsFunc(string(decoded), unicode.IsControl) {
				t.setDirectory(Directory{Path: string(decoded)})
			}
		}
		return
	}
	if t.onEvent == nil {
		return
	}
	var event Event
	switch tag[0] {
	case 'A':
		event.Kind = EventPromptStart
	case 'B':
		event.Kind = EventCommandInput
	case 'C':
		event.Kind = EventCommandStart
	case 'D':
		event.Kind = EventCommandEnd
		if code, _, _ := bytes.Cut(rest, []byte(";")); len(code) > 0 && len(code) <= 11 {
			value, err := strconv.ParseInt(string(code), 10, 32)
			event.ExitCode, event.HasExitCode = int(value), err == nil
			if !event.HasExitCode {
				event.ExitCode = 0
			}
		}
	case 'E':
		if !vscode {
			return
		}
		command, _, _ := bytes.Cut(rest, []byte(";"))
		event.Kind = EventCommandLine
		event.CommandLine = boundedOSCText(decodeShellField(command), false)
	default:
		return
	}
	t.onEvent(event)
}

// decodeShellField decodes VS Code's \xNN byte escapes and escaped
// backslashes. Bound the decoded prefix before allocating for untrusted input.
func decodeShellField(src []byte) []byte {
	dst := make([]byte, 0, min(len(src), maxTitle+utf8.UTFMax))
	for i := 0; i < len(src) && len(dst) < maxTitle+utf8.UTFMax; i++ {
		if src[i] == '\\' && i+1 < len(src) {
			if src[i+1] == '\\' {
				i++
			} else if src[i+1] == 'x' && i+3 < len(src) {
				if v, err := strconv.ParseUint(string(src[i+2:i+4]), 16, 8); err == nil {
					dst = append(dst, byte(v))
					i += 3
					continue
				}
			}
		}
		dst = append(dst, src[i])
	}
	return dst
}

func boundedOSCText(src []byte, stripControls bool) string {
	s := strings.ToValidUTF8(string(src[:min(len(src), maxTitle+utf8.UTFMax)]), "�")
	if stripControls {
		s = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, s)
	}
	if len(s) <= maxTitle {
		return s
	}
	end := maxTitle
	for !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end]
}
