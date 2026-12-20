package main

import "image/color"

// colorSet is the part of the desktop's colour scheme the app draws with.
type colorSet struct {
	window, windowText       color.NRGBA
	list, listText           color.NRGBA // the results list and input fields
	accent                   color.NRGBA
	selection, selectionText color.NRGBA
}

// dark reports whether the window colour is dark.
func (c *colorSet) dark() bool { return isDark(c.window) }

func isDark(c color.NRGBA) bool {
	return 299*int(c.R)+587*int(c.G)+114*int(c.B) < 128*1000
}

// systemColors is nil if the desktop has no readable scheme. UI thread only.
var systemColors *colorSet
