//go:build !tango_dev

package ui

type postCallsite struct{}
type postActivity struct{}

func capturePostCallsite() postCallsite { return postCallsite{} }

func (*Runner) postActivity() postActivity { return postActivity{} }

func (*Runner) reportPostWithoutWork(postCallsite, postActivity) {}
