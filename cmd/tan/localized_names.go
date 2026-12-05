package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

type localizedNames map[string]string

// Decode member by member so duplicate keys are still visible.
func (n *localizedNames) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return errors.New(`"localizedNames" must be an object`)
	}
	names := make(localizedNames)
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return fmt.Errorf("localizedNames: %w", err)
		}
		key := tok.(string)
		tag, _, _, _ := parseLanguageTag(key)
		if tag == "" {
			return fmt.Errorf("localizedNames: %q is not a well-formed BCP 47 language tag", key)
		}
		if _, ok := names[tag]; ok {
			return fmt.Errorf("localizedNames: duplicate language tag %q", key)
		}
		var name string
		if err := dec.Decode(&name); err != nil {
			return fmt.Errorf("localizedNames[%q]: %w", key, err)
		}
		field := "localizedNames." + key
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("%q must contain text", field)
		}
		if err := checkAppName(field, name); err != nil {
			return err
		}
		if strings.ContainsAny(name, "\uFFFE\uFFFF") {
			return fmt.Errorf("%q contains a character forbidden in XML", field)
		}
		names[tag] = name
	}
	*n = names
	return nil
}

// RFC 5646 section 2.1. Validate syntax without requiring a current copy of
// the IANA registry, since syntactically valid future tags are safe to emit.
var languageTag = regexp.MustCompile(`^(?i:([a-z]{2,3}(?:-[a-z]{3}){0,3}|[a-z]{4,8})(-[a-z]{4})?(-[a-z]{2}|-[0-9]{3})?((?:-[0-9][a-z0-9]{3}|-[a-z0-9]{5,8})*)((?:-[0-9a-wy-z](?:-[a-z0-9]{2,8})+)*)(-x(?:-[a-z0-9]{1,8})+)?|x(?:-[a-z0-9]{1,8})+)$`)

const grandfatheredLanguageTags = " art-lojban cel-gaulish en-gb-oed i-ami i-bnn i-default i-enochian i-hak i-klingon i-lux i-mingo i-navajo i-pwn i-tao i-tay i-tsu no-bok no-nyn sgn-be-fr sgn-be-nl sgn-ch-de zh-guoyu zh-hakka zh-min zh-min-nan zh-xiang "

func parseLanguageTag(s string) (tag, lang, script, region string) {
	// Validate ASCII first. Unicode case folding must not accept homoglyphs.
	if strings.IndexFunc(s, func(r rune) bool { return r > 127 }) >= 0 {
		return "", "", "", ""
	}
	s = strings.ToLower(s)
	if s == "" || strings.ContainsRune(s, ' ') {
		return "", "", "", ""
	}
	if strings.Contains(grandfatheredLanguageTags, " "+s+" ") {
		return s, "", "", ""
	}
	m := languageTag.FindStringSubmatch(s)
	if m == nil {
		return "", "", "", ""
	}
	if m[1] == "" {
		return s, "", "", "" // private-use only
	}
	seen := make(map[string]bool)
	for part := range strings.SplitSeq(strings.TrimPrefix(m[4], "-"), "-") {
		if seen[part] {
			return "", "", "", ""
		}
		seen[part] = true
	}
	for part := range strings.SplitSeq(m[5], "-") {
		if len(part) != 1 {
			continue // only the singleton identifies an extension
		}
		if seen[part] {
			return "", "", "", ""
		}
		seen[part] = true
	}
	script = m[2]
	if script != "" {
		script = "-" + strings.ToUpper(script[1:2]) + script[2:]
	}
	region = strings.ToUpper(m[3])
	return m[1] + script + region + m[4] + m[5] + m[6], m[1], strings.TrimPrefix(script, "-"), strings.TrimPrefix(region, "-")
}
