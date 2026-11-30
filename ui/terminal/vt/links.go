package vt

import (
	"bytes"
	"unicode/utf8"
)

const (
	maxLinks   = 1024
	maxLinkURL = 2048
)

type linkKey struct {
	params, url string
}

type links struct {
	active, next uint64
	byID         map[uint64]linkKey
	byKey        map[linkKey]uint64
}

// LinkURL returns the target of id, or an empty string if it has expired.
func (t *Terminal) LinkURL(id uint64) string { return t.links.byID[id].url }

func (t *Terminal) setLink(payload []byte) {
	params, uri, ok := bytes.Cut(payload, []byte(";"))
	if !ok {
		return
	}
	l := &t.links
	t.penOK, l.active = false, 0
	if len(uri) == 0 || len(uri) > maxLinkURL || len(params) > 256 || !utf8.Valid(uri) {
		return
	}
	if bytes.IndexFunc(uri, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0 {
		return
	}
	key := linkKey{params: string(params), url: string(uri)}
	if id := l.byKey[key]; id != 0 {
		l.active = id
		return
	}
	if l.byID == nil {
		l.byID, l.byKey = make(map[uint64]linkKey), make(map[linkKey]uint64)
	}
	l.next++
	if len(l.byID) == maxLinks {
		old := l.next - maxLinks
		delete(l.byKey, l.byID[old])
		delete(l.byID, old)
	}
	l.active = l.next
	l.byID[l.active], l.byKey[key] = key, l.active
}
