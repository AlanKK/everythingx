package main

import (
	"errors"
	"fmt"
	"image/color"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/fsnotify/fsnotify"
)

func onKDE() bool {
	return strings.Contains(strings.ToUpper(os.Getenv("XDG_CURRENT_DESKTOP")), "KDE")
}

// loadSystemColors returns Plasma's colour scheme, or nil on other desktops.
func loadSystemColors() *colorSet {
	if !onKDE() {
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
		{&c.listText, "Colors:View", "ForegroundNormal"},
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

// watchSystemColors calls onChange off the UI thread on each kdeglobals write,
// in any of the directories loadSystemColors reads. It watches even when no
// scheme was found, as the user may pick one later.
func watchSystemColors(onChange func()) {
	if !onKDE() {
		return
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		fmt.Println("Not following colour scheme changes:", err)
		return
	}
	// Watch the directories: KDE replaces the file on each write.
	for _, d := range xdgConfigDirs() {
		if err := w.Add(d); err != nil && !errors.Is(err, fs.ErrNotExist) {
			fmt.Println("Not following colour scheme changes in", d+":", err)
		}
	}
	if len(w.WatchList()) == 0 {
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
