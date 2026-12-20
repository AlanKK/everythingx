package main

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

const testScheme = `[Colors:Selection]
BackgroundNormal=91,53,146
ForegroundNormal=255,255,255

[Colors:View]
BackgroundNormal=20,20,20
ForegroundNormal=210,210,210
DecorationFocus=122,68,201

[Colors:Window]
BackgroundNormal=30,30,30
ForegroundNormal=222,222,222
`

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadSystemColors(t *testing.T) {
	config, data := t.TempDir(), t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("XDG_CONFIG_DIRS", t.TempDir())
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("XDG_DATA_DIRS", t.TempDir())
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")
	globals := filepath.Join(config, "kdeglobals")

	if loadSystemColors() != nil {
		t.Error("colours found without a kdeglobals")
	}
	writeFile(t, globals, "[Colors:Window]\nBackgroundNormal=30,30,30\n")
	if loadSystemColors() != nil {
		t.Error("incomplete scheme used")
	}

	writeFile(t, globals, testScheme)
	c := loadSystemColors()
	if c == nil {
		t.Fatal("scheme in kdeglobals not read")
	}
	if want := (color.NRGBA{R: 122, G: 68, B: 201, A: 255}); c.accent != want {
		t.Errorf("accent = %v, want %v", c.accent, want)
	}
	if !c.dark() {
		t.Error("dark scheme taken for a light one")
	}

	writeFile(t, globals, "[General]\nColorScheme=Mine\n")
	writeFile(t, filepath.Join(data, "color-schemes", "Mine.colors"), testScheme)
	if loadSystemColors() == nil {
		t.Error("scheme named in kdeglobals not read")
	}

	t.Setenv("XDG_CURRENT_DESKTOP", "GNOME")
	if loadSystemColors() != nil {
		t.Error("KDE colours used on GNOME")
	}
}

// A theme or accent from Preferences overrides the desktop's.
func TestThemeSystemColors(t *testing.T) {
	defer func(c *colorSet) { systemColors = c }(systemColors)
	path := filepath.Join(t.TempDir(), "kdeglobals")
	writeFile(t, path, testScheme)
	systemColors = readColorScheme(path)

	p := defaultPrefs()
	th := &everythingxTheme{}
	th.setPrefs(p)
	if got := th.Color(theme.ColorNameBackground, theme.VariantLight); got != systemColors.window {
		t.Errorf("background = %v, want the desktop's", got)
	}
	if got := th.Color(colorNameSelectedRow, theme.VariantLight); got != systemColors.selection {
		t.Errorf("selected row = %v, want the desktop's", got)
	}
	if th.Variant() != theme.VariantDark {
		t.Error("variant doesn't follow the desktop's scheme")
	}

	p.Theme, p.Accent = themeLight, theme.ColorRed
	th.setPrefs(p)
	red, _ := accentColor(theme.ColorRed)
	if got := th.Color(theme.ColorNameBackground, theme.VariantDark); got != theme.DefaultTheme().Color(theme.ColorNameBackground, theme.VariantLight) {
		t.Errorf("background with Light chosen = %v", got)
	}
	if got := th.Color(colorNameSelectedRow, theme.VariantDark); got != red.color {
		t.Errorf("selected row with Red chosen = %v, want %v", got, red.color)
	}
}

// A scheme can pair a dark window with a light list. Text on the list and in
// the search box must then use the list's text colour, not the window's.
func TestMixedSchemeListText(t *testing.T) {
	defer func(c *colorSet) { systemColors = c }(systemColors)
	dark, light := color.NRGBA{R: 49, G: 54, B: 59, A: 255}, color.NRGBA{R: 252, G: 252, B: 252, A: 255}
	systemColors = &colorSet{window: dark, windowText: light, list: light, listText: dark}

	th := &everythingxTheme{}
	th.setPrefs(defaultPrefs())
	if got := th.Color(cellColor(false), th.Variant()); got != dark {
		t.Errorf("row text = %v, want the list's %v", got, dark)
	}
	if got := (listTheme{th}).Color(theme.ColorNameForeground, th.Variant()); got != dark {
		t.Errorf("search text = %v, want the list's %v", got, dark)
	}
	if got := th.Color(theme.ColorNameForeground, th.Variant()); got != light {
		t.Errorf("window text = %v, want %v", got, light)
	}
	// A Select fills with these instead of the input background.
	for _, n := range []fyne.ThemeColorName{theme.ColorNameHover, theme.ColorNameFocus} {
		if got := (listTheme{th}).Color(n, th.Variant()).(color.NRGBA); got.A != 0xff || isDark(got) {
			t.Errorf("%s = %v, want an opaque light colour behind dark text", n, got)
		}
	}
	if th.listVariant() != theme.VariantLight {
		t.Error("light list taken for a dark one")
	}
}

// Changes are seen in every config directory, even if no scheme was readable
// at startup.
func TestWatchSystemColors(t *testing.T) {
	defer func(c *colorSet) { systemColors = c }(systemColors)
	systemColors = nil
	home, sys := t.TempDir(), t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("XDG_CONFIG_DIRS", filepath.Join(sys, "missing")+":"+sys)
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")

	changed := make(chan struct{}, 100)
	watchSystemColors(func() { changed <- struct{}{} })
	for _, d := range []string{home, sys} {
		for len(changed) > 0 {
			<-changed
		}
		writeFile(t, filepath.Join(d, "kdeglobals"), testScheme)
		select {
		case <-changed:
		case <-time.After(5 * time.Second):
			t.Fatalf("no change reported for %s", d)
		}
		time.Sleep(50 * time.Millisecond) // let the write's other events arrive
	}
}
