// Package textshape connects the text package to retained labels.
package textshape

// Label is installed by ui/text as func(string, Style, Options) *Layout.
// The UI casts it once at initialization to keep the shaping call typed.
var Label any
