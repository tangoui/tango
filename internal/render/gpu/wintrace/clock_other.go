//go:build !windows

package wintrace

const Enabled = false

func Stamp() int64 { return 0 }
