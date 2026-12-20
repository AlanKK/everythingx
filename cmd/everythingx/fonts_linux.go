package main

import (
	"context"
	"math"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// fontLookupTimeout bounds the whole lookup, so a missing or slow session bus
// (WSL, a bare X session) can't hold up the window.
const fontLookupTimeout = time.Second

// systemFontPaths finds the files of the desktop's UI font: regular, bold,
// italic and bold italic, "" for any not found. The family is Plasma's general
// font on KDE, else GNOME's interface font, as GTK apps use it, else
// fontconfig's sans-serif. Each is resolved through fontconfig, which
// substitutes a family that isn't installed just as GTK does, so the result
// matches what the desktop's apps draw with.
func systemFontPaths() ([4]string, float32) {
	ctx, cancel := context.WithTimeout(context.Background(), fontLookupTimeout)
	defer cancel()

	family := "sans-serif"
	var size float32
	if onKDE() {
		family, size = kdeFont()
	} else if out, err := exec.CommandContext(ctx, "gsettings", "get", "org.gnome.desktop.interface", "font-name").Output(); err == nil {
		if f := gtkFontFamily(string(out)); f != "" {
			family = f
		}
		size = gtkFontPixels(string(out))
	}

	var paths [4]string
	var wg sync.WaitGroup
	for i, style := range []string{"", ":weight=bold", ":slant=italic", ":weight=bold:slant=italic"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, err := exec.CommandContext(ctx, "fc-match", "-f", "%{file}", family+style).Output()
			if err == nil {
				paths[i] = strings.TrimSpace(string(out))
			}
		}()
	}
	wg.Wait()
	return paths, size
}

// kdeFont returns the family and pixel size of Plasma's general font. Plasma
// stores it only once it is changed, so without one this is Plasma's default.
// GNOME's setting is no guide here: it holds Plasma's font only if
// kde-gtk-config is installed to copy it there.
func kdeFont() (string, float32) {
	for _, d := range xdgConfigDirs() {
		if family, size := qtFont(iniValue(filepath.Join(d, "kdeglobals"), "General", "font")); family != "" {
			return family, size
		}
	}
	return "Noto Sans", pointsToPixels(10)
}

// qtFont takes the family and pixel size from a font as Qt stores it:
// "family,points,pixels,...", with -1 for whichever size isn't set.
func qtFont(desc string) (string, float32) {
	fields := strings.Split(desc, ",")
	family := strings.TrimSpace(fields[0])
	if family == "" || len(fields) < 3 {
		return family, 0
	}
	if points, err := strconv.ParseFloat(strings.TrimSpace(fields[1]), 32); err == nil && points > 0 {
		return family, pointsToPixels(points)
	}
	if pixels, err := strconv.ParseFloat(strings.TrimSpace(fields[2]), 32); err == nil && pixels > 0 {
		return family, float32(pixels)
	}
	return family, 0
}

// pointsToPixels converts to whole pixels at 96 DPI.
func pointsToPixels(points float64) float32 {
	return float32(math.Round(points * 96 / 72))
}

// gtkFontFamily takes the family from a GTK font description as gsettings
// prints it, such as "'Cantarell 11'" or "'Noto Sans Bold 10'". Fontconfig
// names a style with ":" rather than after a space, so a style word in the
// description is left on the family; fc-match then still finds the family.
func gtkFontFamily(setting string) string {
	desc := strings.Trim(strings.TrimSpace(setting), "'\"")
	fields := strings.Fields(desc)
	if n := len(fields); n > 1 && strings.Trim(fields[n-1], "0123456789.") == "" {
		fields = fields[:n-1] // the point size
	}
	return strings.Join(fields, " ")
}

// gtkFontPixels returns a GTK font description's size in whole pixels at 96 DPI, or 0.
func gtkFontPixels(setting string) float32 {
	fields := strings.Fields(strings.Trim(strings.TrimSpace(setting), "'\""))
	if len(fields) < 2 {
		return 0
	}
	points, err := strconv.ParseFloat(fields[len(fields)-1], 32)
	if err != nil || points <= 0 {
		return 0
	}
	return pointsToPixels(points)
}
