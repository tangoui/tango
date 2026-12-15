//go:build !tango_dev

package ui

type purityState struct{}
type purityScope struct{}

func recordScopeSite(*rscope)           {}
func (r *Runner) beginPurityFrame(bool) {}
func (r *Runner) purityProbe() bool     { return false }
func (r *Runner) finishPurityFrame(int) {}
