//go:build tango_dev

package ui

import (
	"log"
	"reflect"
	"runtime"
	"sync"
)

var uncomparablePropSites sync.Map

func reportUncomparableProps(props any) {
	if props == nil || reflect.ValueOf(props).Comparable() {
		return
	}
	pc, file, line, ok := runtime.Caller(3)
	if ok {
		if _, reported := uncomparablePropSites.LoadOrStore(pc, struct{}{}); !reported {
			log.Printf("tango: Comp props contain an uncomparable value at %s:%d", file, line)
		}
	}
}
