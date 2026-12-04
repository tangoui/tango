//go:build !windows

package mpv

func OutputOptions(bool) []Option { return nil }

func OutputFileOptions(_ string, options []Option, _ bool) []Option { return options }
