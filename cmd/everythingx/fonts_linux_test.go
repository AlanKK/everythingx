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

func TestGTKFontPixels(t *testing.T) {
	for in, want := range map[string]float32{
		"'Inter  10'\n":    13, // 13.33px
		"'Cantarell 11'":   15, // 14.67px
		"'Noto Sans 10.5'": 14,
		"'Inter'":          0,
		"''":               0,
	} {
		if got := gtkFontPixels(in); got != want {
			t.Errorf("gtkFontPixels(%q) = %v, want %v", in, got, want)
		}
	}
}
