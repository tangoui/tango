//go:build !darwin || ios || tango_gotext

package text

func asciiTextLayout(int, string, Style, Options) *Layout { return nil }

func asciiLearnLayout(int, string, Style, Options, *Layout) {}
