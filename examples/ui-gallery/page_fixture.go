package main

import "github.com/tangoui/tango/ui"

// Tests can capture a page's state initializer separately from its
// screenshot interactions. The gallery executable leaves this hook nil.
var registerGalleryFixture func(name string, reset func(), fresh func() func(*ui.Context))

func registerGalleryReset(name string, reset func()) {
	if registerGalleryFixture != nil && reset != nil {
		registerGalleryFixture(name, reset, nil)
	}
}

func registerGalleryFactory(name string, mk func() (func(*ui.Context), func(*ui.Driver))) {
	if registerGalleryFixture != nil {
		registerGalleryFixture(name, nil, func() func(*ui.Context) {
			render, _ := mk()
			return render
		})
	}
}
