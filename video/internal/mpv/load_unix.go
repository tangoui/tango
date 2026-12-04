//go:build darwin || linux

package mpv

import (
	"fmt"
	"github.com/ebitengine/purego"
)

func openLibrary(path string) (func(string) (uintptr, error), func(), error) {
	handle, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil, nil, err
	}
	return unixSymbolLookup(handle), func() { _ = purego.Dlclose(handle) }, nil
}

func unixSymbolLookup(handle uintptr) func(string) (uintptr, error) {
	return func(name string) (uintptr, error) { return purego.Dlsym(handle, name) }
}

// bindLibrary also binds the CGL and GL functions used by the darwin renderer.
func bindLibrary(handle uintptr, symbols []nativeSymbol) error {
	return bindSymbols(unixSymbolLookup(handle), symbols)
}

type nativeSymbol struct {
	name   string
	target any
}

func bindSymbols(lookup func(string) (uintptr, error), symbols []nativeSymbol) error {
	for _, symbol := range symbols {
		addr, err := lookup(symbol.name)
		if err != nil {
			return fmt.Errorf("%s: %w", symbol.name, err)
		}
		purego.RegisterFunc(symbol.target, addr)
	}
	return nil
}
