//go:build linux

package main

import (
	"path/filepath"
	"testing"
)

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

func TestKDEFont(t *testing.T) {
	home, sys := t.TempDir(), t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("XDG_CONFIG_DIRS", sys)
	check := func(wantFamily string, wantSize float32) {
		t.Helper()
		if family, size := kdeFont(); family != wantFamily || size != wantSize {
			t.Errorf("kdeFont() = %q %v, want %q %v", family, size, wantFamily, wantSize)
		}
	}
	check("Noto Sans", 13) // Plasma's default, which it doesn't store
	writeFile(t, filepath.Join(sys, "kdeglobals"), "[General]\nfont=Inter,12,-1,5,50,0,0,0,0,0\n")
	check("Inter", 16)
	writeFile(t, filepath.Join(home, "kdeglobals"), "[General]\nfont=Ubuntu Sans,-1,18,5,50,0,0,0,0,0\n")
	check("Ubuntu Sans", 18)
}
