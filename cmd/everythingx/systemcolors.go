package main

import "image/color"

// colorSet is the part of the desktop's colour scheme the app draws with.
type colorSet struct {
	window, windowText, list color.NRGBA
	accent                   color.NRGBA
	selection, selectionText color.NRGBA
}

// dark reports whether the window colour is dark.
func (c *colorSet) dark() bool {
	return 299*int(c.window.R)+587*int(c.window.G)+114*int(c.window.B) < 128*1000
}

// systemColors is nil if the desktop has no readable scheme. UI thread only.
var systemColors *colorSet
