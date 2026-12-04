//go:build linux

package main

import "testing"

func TestGTKFontFamily(t *testing.T) {
	for in, want := range map[string]string{
		"'Cantarell 11'\n":   "Cantarell",
		"'Ubuntu Sans 10.5'": "Ubuntu Sans",
		"'Noto Sans Bold 9'": "Noto Sans Bold",
		"'Inter'":            "Inter",
		"''":                 "",
	} {
		if got := gtkFontFamily(in); got != want {
			t.Errorf("gtkFontFamily(%q) = %q, want %q", in, got, want)
		}
	}
}
