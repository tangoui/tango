package vt

import (
	"bytes"
	"encoding/base64"
	"unicode/utf8"
)

// ClipboardRequest is an OSC 52 operation on the system clipboard.
// Read requests carry no Text. A write with empty Text clears the clipboard.
type ClipboardRequest struct {
	Read            bool
	Selection, Text string
}

func (t *Terminal) oscClipboard(data []byte) {
	if t.clipboard == nil {
		return
	}
	target, encoded, ok := bytes.Cut(data, []byte(";"))
	if !ok || len(target) != 0 && !bytes.Equal(target, []byte("c")) {
		return
	}
	if bytes.Equal(encoded, []byte("?")) {
		t.clipboard(ClipboardRequest{Read: true, Selection: "c"})
		return
	}
	decoded := make([]byte, base64.StdEncoding.DecodedLen(len(encoded)))
	n, err := base64.StdEncoding.Strict().Decode(decoded, encoded)
	if err == nil && utf8.Valid(decoded[:n]) {
		t.clipboard(ClipboardRequest{Selection: "c", Text: string(decoded[:n])})
	}
}

// EncodeClipboardReply encodes a successful OSC 52 read of the system
// clipboard. Invalid or oversized input produces nil.
func EncodeClipboardReply(selection, text string) []byte {
	if selection != "" && selection != "c" || len(text) > (maxStringLen-5)/4*3 || !utf8.ValidString(text) {
		return nil
	}
	reply := base64.StdEncoding.AppendEncode([]byte("\x1b]52;c;"), []byte(text))
	return append(reply, '\x1b', '\\')
}
