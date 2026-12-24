//go:build tango_dev

package ui

import (
	"fmt"
	"log"
	"runtime"

	"github.com/tangoui/tango/ui/internal/reactive"
)

type propertyBindingSite string

type propertyEvaluation struct {
	site   propertyBindingSite
	writes uint64
}

func propertyCallsite() propertyBindingSite {
	if _, file, line, ok := runtime.Caller(2); ok {
		return propertyBindingSite(fmt.Sprintf("%s:%d", file, line))
	}
	return ""
}

func (c *Context) beginPropertyEvaluation(site propertyBindingSite) propertyEvaluation {
	before := propertyEvaluation{c.propertySite, reactive.SourceWriteCount()}
	c.propertySite = site
	return before
}

func (c *Context) finishPropertyEvaluation(before propertyEvaluation) {
	site := c.propertySite
	c.propertySite = before.site
	if site == "" || reactive.SourceWriteCount() == before.writes {
		return
	}
	if _, seen := reportedPuritySites.LoadOrStore(string(site), struct{}{}); !seen {
		if purityReport != nil {
			purityReport(string(site))
			return
		}
		log.Printf("tango: property binding at %s published a signal write during evaluation", site)
	}
}

func (c *Context) checkPropertyBuild() {
	if c.propertySite != "" {
		panic(fmt.Sprintf("tango: property binding at %s created a widget", c.propertySite))
	}
}
