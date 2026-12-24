package ui

import (
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
)

type formatSource interface {
	formatValue(*Context) any
}

func (s *Signal[T]) formatValue(c *Context) any   { return s.Get(c) }
func (m *Computed[T]) formatValue(c *Context) any { return m.Get(c) }

// Textf formats a paragraph. Signal and Computed arguments supply their
// current values and update the text when those values change.
func Textf(c *Context, format string, args ...any) *Label {
	var sources []formatSource
	for i, arg := range args {
		if source, ok := arg.(formatSource); ok {
			if sources == nil {
				sources = make([]formatSource, len(args))
			}
			sources[i] = source
		}
	}
	if sources == nil {
		return Text(c, sprintfPropertyValues(format, args))
	}
	values := append([]any(nil), args...)
	parts := parsePropertyFormat(format, len(values))
	return bindText(c, propertyCallsite(), func() string {
		for i, source := range sources {
			if source != nil {
				values[i] = source.formatValue(c)
			}
		}
		if parts != nil {
			if text, ok := appendPropertyFormat(parts, values); ok {
				return text
			}
		}
		return sprintfPropertyValues(format, values)
	})
}

// Textf accepts reactive sources and formats their values. Keep fmt's
// variadic call outside Textf so vet does not check the source wrappers
// against the format verbs.
func sprintfPropertyValues(format string, values []any) string {
	return fmt.Sprintf(format, values...)
}

type propertyFormatPart struct {
	literal   string
	verb      byte
	width     int
	precision int
	zero      bool
}

// Parse the common formats once. Other fmt directives, indexes and flags
// use fmt for the entire format so that argument consumption stays exact.
func parsePropertyFormat(format string, args int) []propertyFormatPart {
	var parts []propertyFormatPart
	for {
		literal, directive, found := strings.Cut(format, "%")
		if literal != "" {
			parts = append(parts, propertyFormatPart{literal: literal})
		}
		if !found {
			break
		}
		if directive == "" {
			return nil
		}
		if directive[0] == '%' {
			parts = append(parts, propertyFormatPart{literal: "%"})
			format = directive[1:]
			continue
		}
		part := propertyFormatPart{precision: -1, zero: directive[0] == '0'}
		width, rest := propertyFormatNumber(directive)
		part.width = width
		if rest != "" && rest[0] == '.' {
			part.precision, rest = propertyFormatNumber(rest[1:])
		}
		if rest == "" || width > 256 || part.precision > 64 {
			return nil
		}
		part.verb = rest[0]
		switch part.verb {
		case 's':
			if part.width != 0 || part.zero || part.precision >= 0 {
				return nil
			}
		case 'd':
			if part.precision >= 0 {
				return nil
			}
		case 'f':
			if part.precision < 0 {
				part.precision = 6
			}
		default:
			return nil
		}
		parts = append(parts, part)
		args--
		format = rest[1:]
	}
	if args != 0 {
		return nil
	}
	return parts
}

func propertyFormatNumber(s string) (int, string) {
	value := 0
	for len(s) > 0 && s[0] >= '0' && s[0] <= '9' {
		value = value*10 + int(s[0]-'0')
		if value > 256 {
			return value, ""
		}
		s = s[1:]
	}
	return value, s
}

func appendPropertyFormat(parts []propertyFormatPart, values []any) (string, bool) {
	var scratch [64]byte
	result := scratch[:0]
	arg := 0
	for _, part := range parts {
		if part.verb == 0 {
			result = append(result, part.literal...)
			continue
		}
		value := values[arg]
		arg++
		if _, ok := value.(fmt.Formatter); ok {
			return "", false
		}
		v := reflect.ValueOf(value)
		if part.verb == 's' {
			if v.Kind() != reflect.String {
				return "", false
			}
			switch value.(type) {
			case fmt.Stringer, error:
				return "", false
			}
			result = append(result, v.String()...)
			continue
		}
		var number [32]byte
		digits := number[:0]
		switch {
		case part.verb == 'd' && v.Kind() >= reflect.Int && v.Kind() <= reflect.Int64:
			digits = strconv.AppendInt(digits, v.Int(), 10)
		case part.verb == 'd' && v.Kind() >= reflect.Uint && v.Kind() <= reflect.Uintptr:
			digits = strconv.AppendUint(digits, v.Uint(), 10)
		case part.verb == 'f' && (v.Kind() == reflect.Float32 || v.Kind() == reflect.Float64):
			f := v.Float()
			if math.IsInf(f, 0) || math.IsNaN(f) {
				return "", false
			}
			digits = strconv.AppendFloat(digits, f, 'f', part.precision, v.Type().Bits())
		default:
			return "", false
		}
		pad := part.width - len(digits)
		padding := byte(' ')
		if part.zero && pad > 0 {
			padding = '0'
			if digits[0] == '-' {
				result, digits = append(result, '-'), digits[1:]
			}
		}
		for range pad {
			result = append(result, padding)
		}
		result = append(result, digits...)
	}
	return string(result), true
}
