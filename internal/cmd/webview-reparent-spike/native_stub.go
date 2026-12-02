//go:build !darwin || !cgo || ios

package main

func keepRenderingWhenCovered(uintptr) {}

func probeNative(uintptr) error    { return nil }
func verifyNative(pageState) error { return nil }
