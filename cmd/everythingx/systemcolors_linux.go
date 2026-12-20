package main

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"

	"github.com/fsnotify/fsnotify"
)

// loadSystemColors returns Plasma's colour scheme, or nil on other desktops.
func loadSystemColors() *colorSet {
	if !strings.Contains(strings.ToUpper(os.Getenv("XDG_CURRENT_DESKTOP")), "KDE") {
		return nil
	}
	for _, d := range xdgConfigDirs() {
		globals := filepath.Join(d, "kdeglobals")
		if c := readColorScheme(globals); c != nil {
			return c
		}
		// Some kdeglobals files name the scheme without its colours.
		name := iniValue(globals, "General", "ColorScheme")
		if name == "" {
			continue
		}
		for _, data := range xdgDataDirs() {
			if c := readColorScheme(filepath.Join(data, "color-schemes", name+".colors")); c != nil {
				return c
			}
		}
	}
	return nil
}

// readColorScheme returns nil if the file lacks any of the colours.
func readColorScheme(path string) *colorSet {
	var c colorSet
	for _, f := range []struct {
		dst          *color.NRGBA
		section, key string
	}{
		{&c.window, "Colors:Window", "BackgroundNormal"},
		{&c.windowText, "Colors:Window", "ForegroundNormal"},
		{&c.list, "Colors:View", "BackgroundNormal"},
		{&c.accent, "Colors:View", "DecorationFocus"},
		{&c.selection, "Colors:Selection", "BackgroundNormal"},
		{&c.selectionText, "Colors:Selection", "ForegroundNormal"},
	} {
		rgb := color.NRGBA{A: 0xff}
		if n, _ := fmt.Sscanf(iniValue(path, f.section, f.key), "%d,%d,%d", &rgb.R, &rgb.G, &rgb.B); n != 3 {
			return nil
		}
		*f.dst = rgb
	}
	return &c
}

// watchSystemColors calls onChange off the UI thread on each kdeglobals write.
func watchSystemColors(onChange func()) {
	if systemColors == nil {
		return
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		fmt.Println("Not following colour scheme changes:", err)
		return
	}
	// Watch the directory: KDE replaces the file on each write.
	if err := w.Add(xdgConfigDirs()[0]); err != nil {
		fmt.Println("Not following colour scheme changes:", err)
		w.Close()
		return
	}
	go func() {
		for {
			select {
			case e, ok := <-w.Events:
				if !ok {
					return
				}
				if filepath.Base(e.Name) == "kdeglobals" && e.Has(fsnotify.Create|fsnotify.Write) {
					onChange()
				}
			case _, ok := <-w.Errors:
				if !ok {
					return
				}
			}
		}
	}()
}
