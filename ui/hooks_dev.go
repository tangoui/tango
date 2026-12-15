//go:build tango_dev

package ui

import (
	"log"
	"runtime"
	"sync"
)

var hookMismatchSites sync.Map

func reportHookMismatch(skip int) {
	if pc, file, line, ok := runtime.Caller(skip); ok {
		if _, seen := hookMismatchSites.LoadOrStore(pc, struct{}{}); !seen {
			log.Printf("tango: hook order changed at %s:%d", file, line)
		}
	}
}
