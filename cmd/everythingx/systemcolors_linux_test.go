package main

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2/theme"
)

const testScheme = `[Colors:Selection]
BackgroundNormal=91,53,146
ForegroundNormal=255,255,255

[Colors:View]
BackgroundNormal=20,20,20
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
