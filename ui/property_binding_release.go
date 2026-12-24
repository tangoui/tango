//go:build !tango_dev

package ui

type propertyBindingSite struct{}

func propertyCallsite() propertyBindingSite { return propertyBindingSite{} }

func (*Context) beginPropertyEvaluation(propertyBindingSite) struct{} { return struct{}{} }
func (*Context) finishPropertyEvaluation(struct{})                    {}
func (*Context) checkPropertyBuild()                                  {}
