//go:build !tango_dev

package ui

type postCallsite struct{}

func capturePostCallsite() postCallsite { return postCallsite{} }

func (*Runner) reportPostWithoutWork(postCallsite) {}
