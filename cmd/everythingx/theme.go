package main

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
)

// colorNameMatch is the colour of the matched part of a name in the results.
const colorNameMatch fyne.ThemeColorName = "everythingxMatch"

// colorNameGrid is the colour of the results table's column dividers and the
// rules around its header: the darker grey of GTK's tree view lines, which
// read better than Fyne's separator colour does on a white list.
const colorNameGrid fyne.ThemeColorName = "everythingxGrid"

// Results list colours. Fyne's background and primary are the fallbacks.
const (
	colorNameList        fyne.ThemeColorName = "everythingxList"
	colorNameSelectedRow fyne.ThemeColorName = "everythingxSelectedRow"

	// Text on colorNameList or an input field. A desktop scheme can pair a
	// dark window with a light list, so the window's text colour won't do.
	colorNameListText        fyne.ThemeColorName = "everythingxListText"
	colorNameListPlaceHolder fyne.ThemeColorName = "everythingxListPlaceHolder"
	colorNameListHover       fyne.ThemeColorName = "everythingxListHover"
)

var (
	gridLight = color.NRGBA{R: 0xc5, G: 0xc7, B: 0xc8, A: 0xff}
	gridDark  = color.NRGBA{R: 0x3d, G: 0x3e, B: 0x42, A: 0xff}
)

// namedColor is one of the swatches on the Appearance tab.
type namedColor struct {
	name  string
	label string
	color color.NRGBA
	// onColor is the text colour that reads on top of color.
	onColor color.NRGBA
}

var (
	onLight = color.NRGBA{R: 0x17, G: 0x17, B: 0x18, A: 0xff}
	onDark  = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
)

// accentColors are Fyne's own primary colours, so an accent picked here looks
// the same as one picked in Fyne's settings app. Blue is Fyne's default.
var accentColors = []namedColor{
	{theme.ColorBlue, "Blue", color.NRGBA{R: 0x29, G: 0x6f, B: 0xf6, A: 0xff}, onDark},
	{theme.ColorPurple, "Purple", color.NRGBA{R: 0x9c, G: 0x27, B: 0xb0, A: 0xff}, onDark},
	{theme.ColorRed, "Red", color.NRGBA{R: 0xf4, G: 0x43, B: 0x36, A: 0xff}, onDark},
	{theme.ColorOrange, "Orange", color.NRGBA{R: 0xff, G: 0x98, B: 0x00, A: 0xff}, onLight},
	{theme.ColorYellow, "Yellow", color.NRGBA{R: 0xff, G: 0xeb, B: 0x3b, A: 0xff}, onLight},
	{theme.ColorGreen, "Green", color.NRGBA{R: 0x8b, G: 0xc3, B: 0x4a, A: 0xff}, onLight},
	{theme.ColorBrown, "Brown", color.NRGBA{R: 0x79, G: 0x55, B: 0x48, A: 0xff}, onDark},
	{theme.ColorGray, "Gray", color.NRGBA{R: 0x9e, G: 0x9e, B: 0x9e, A: 0xff}, onLight},
}

// accentColor looks up a colour by name, reporting false for an unknown one.
// "" is valid and means the default: it returns a zero namedColor and true.
func accentColor(name string) (namedColor, bool) {
	if name == "" {
		return namedColor{}, true
	}
	for _, c := range accentColors {
		if c.name == name {
			return c, true
		}
	}
	return namedColor{}, false
}

// Default swatches: what "" looks like for the accent and the match colour.
// Fyne's default primary is blue and its warning colour, which the match
// highlight used before it could be changed, is orange.
const (
	defaultAccentName = theme.ColorBlue
	defaultMatchName  = theme.ColorOrange
)

// everythingxTheme is the app's theme. Its zero value is Fyne's default theme
// with the app's fonts and sizes. The appearance preferences are copied into
// it by setPrefs rather than read on each call, since Color and Size run for
// every object on every paint.
type everythingxTheme struct {
	// forced is true when the user picked Light or Dark rather than following
	// the system; variant is then the one they picked.
	forced  bool
	variant fyne.ThemeVariant

	accent *namedColor // nil for Fyne's default primary colour
	match  *namedColor // nil for the default match colour

	textScale float32 // 0 means 1

	font    string // fontSystem, fontFyne or fontMono; "" is fontSystem
	compact bool   // tighter rows and controls, like a GTK app
}

var _ fyne.Theme = (*everythingxTheme)(nil)

// setPrefs copies the appearance preferences into the theme. Call
// Settings().SetTheme with it afterwards so the windows repaint.
func (th *everythingxTheme) setPrefs(p appPrefs) {
	th.forced = p.Theme != themeSystem
	th.variant = theme.VariantLight
	if p.Theme == themeDark {
		th.variant = theme.VariantDark
	}

	th.accent = nil
	if c, _ := accentColor(p.Accent); c.name != "" {
		th.accent = &c
	}
	th.match = nil
	if c, _ := accentColor(p.MatchColor); c.name != "" {
		th.match = &c
	}
	th.textScale = float32(p.TextScale)
	th.font = p.Font
	th.compact = p.Density == densityCompact
}

// Variant is the variant the theme draws with: the forced one, or else the
// system's. Use it rather than Settings().ThemeVariant(), which reports the
// system's even when the user forced the other.
func (th *everythingxTheme) Variant() fyne.ThemeVariant {
	if th.forced {
		return th.variant
	}
	if systemColors != nil {
		if systemColors.dark() {
			return theme.VariantDark
		}
		return theme.VariantLight
	}
	return fyne.CurrentApp().Settings().ThemeVariant()
}

// listVariant is the variant that suits the results list's background.
func (th *everythingxTheme) listVariant() fyne.ThemeVariant {
	if systemColors == nil || th.forced {
		return th.Variant()
	}
	if isDark(systemColors.list) {
		return theme.VariantDark
	}
	return theme.VariantLight
}

// Font draws with the chosen font. Monospace text, such as the command on the
// Shortcut tab, is Roboto Mono whatever the choice.
func (th *everythingxTheme) Font(s fyne.TextStyle) fyne.Resource {
	if s.Monospace || th.font == fontMono {
		return robotoMono(s)
	}
	if th.font != fontFyne && systemFonts != nil {
		return systemFonts.face(s)
	}
	return theme.DefaultTheme().Font(s)
}

func robotoMono(s fyne.TextStyle) fyne.Resource {
	if s.Bold {
		if s.Italic {
			return resourceRobotoMonoBoldItalic
		}
		return resourceRobotoMonoBold
	}
	if s.Italic {
		return resourceRobotoMonoItalic
	}
	return resourceRobotoMonoRegular
}

func (th *everythingxTheme) Color(n fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	if th.forced || systemColors != nil {
		v = th.Variant()
	}

	if n == colorNameMatch {
		if th.match != nil {
			return th.match.color
		}
		n = theme.ColorNameWarning
	}

	if a := th.accent; a != nil {
		// Fyne derives focus and selection from its own primary colour, so
		// derive them here too or the selected row clashes with the accent.
		// The alphas are the ones Fyne's default theme uses.
		switch n {
		case theme.ColorNamePrimary, theme.ColorNameHyperlink, colorNameSelectedRow:
			return a.color
		case theme.ColorNameForegroundOnPrimary:
			return a.onColor
		case theme.ColorNameFocus:
			return withAlpha(a.color, 0x2a)
		case theme.ColorNameSelection:
			return withAlpha(a.color, 0x40)
		}
	} else if c := systemColors; c != nil {
		switch n {
		case theme.ColorNamePrimary, theme.ColorNameHyperlink:
			return c.accent
		case theme.ColorNameForegroundOnPrimary:
			return c.selectionText
		case theme.ColorNameFocus:
			return withAlpha(c.accent, 0x2a)
		case theme.ColorNameSelection:
			return withAlpha(c.accent, 0x40)
		case colorNameSelectedRow:
			return c.selection
		}
	}

	// The table's header row is the colour of the rows, with rules above and
	// below (sortHeader), as GTK column headers are.
	if n == theme.ColorNameHeaderBackground {
		n = theme.ColorNameBackground
	}
	if n == colorNameGrid {
		if v == theme.VariantDark {
			return gridDark
		}
		return gridLight
	}

	if c := systemColors; c != nil && !th.forced {
		switch n {
		case theme.ColorNameBackground, theme.ColorNameMenuBackground, theme.ColorNameOverlayBackground:
			return c.window
		case theme.ColorNameForeground:
			return c.windowText
		case theme.ColorNameInputBackground, colorNameList:
			return c.list
		case colorNameListText:
			return c.listText
		}
	}
	switch n {
	case colorNameListText:
		n = theme.ColorNameForeground
	case colorNameListPlaceHolder:
		n, v = theme.ColorNamePlaceHolder, th.listVariant()
	case colorNameListHover:
		n, v = theme.ColorNameHover, th.listVariant()
	case colorNameList:
		n = theme.ColorNameBackground
	case colorNameSelectedRow:
		n = theme.ColorNamePrimary
	}

	return theme.DefaultTheme().Color(n, v)
}

func withAlpha(c color.NRGBA, a uint8) color.NRGBA {
	c.A = a
	return c
}

// Icon delegates to the default theme so the file-type icons in the results
// table resolve to their own artwork. The app/about artwork references the
// bundled logo resources directly, not through the theme.
func (*everythingxTheme) Icon(n fyne.ThemeIconName) fyne.Resource {
	return theme.DefaultTheme().Icon(n)
}

// compactIconSize is the inline icon size at Compact density, the 16px of a
// GTK list view's icons, rather than Fyne's 20.
const compactIconSize = 16

func (th *everythingxTheme) Size(n fyne.ThemeSizeName) float32 {

	switch n {
	// case theme.SizeNameWindowTitleBarHeight:
	// return 26 // does nothing
	// case theme.SizeNameHeadingText: // does nothing
	// return 24
	case theme.SizeNameSeparatorThickness:
		// Thin visible column/row dividers. Also makes the drag-to-resize
		// affordance discoverable in the table header.
		return 1
	case theme.SizeNameLineSpacing:
		return 4
	case theme.SizeNamePadding:
		// The table derives its column-divider grab zone from padding
		// (widget.Table.columnAt). A zero here makes columns impossible to
		// resize by dragging, so keep a small non-zero value. Lowering it
		// fits more rows on screen at the cost of a narrower drag target.
		return 4
	case theme.SizeNameInnerPadding:
		// The space inside a cell, entry or button, which sets the row
		// height. Compact matches the row spacing of GTK list views.
		if th.compact {
			return 3
		}
		return theme.DefaultTheme().Size(n)
	case theme.SizeNameText, theme.SizeNameCaptionText, theme.SizeNameHeadingText,
		theme.SizeNameSubHeadingText, theme.SizeNameInlineIcon:
		// Icons in rows scale with the text so rows keep their proportions.
		size := theme.DefaultTheme().Size(n)
		if n == theme.SizeNameInlineIcon {
			if th.compact {
				size = compactIconSize
			}
		} else if systemFonts != nil && systemFonts.size > 0 && th.font != fontFyne && th.font != fontMono {
			size *= systemFonts.size / theme.DefaultTheme().Size(theme.SizeNameText)
		}
		if th.textScale > 0 {
			size *= th.textScale
		}
		return size

	default:
		return theme.DefaultTheme().Size(n)
	}
}

// listTheme is the app's theme for widgets drawn on the list or input
// background. Pop-up menus don't inherit it, and draw on the window colour.
type listTheme struct {
	*everythingxTheme
}

func (l listTheme) Color(n fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	switch n {
	case theme.ColorNameForeground:
		n = colorNameListText
	case theme.ColorNamePlaceHolder:
		n = colorNameListPlaceHolder
	case theme.ColorNameHover, theme.ColorNameFocus:
		// A Select fills with these instead of the input background, so
		// tint that rather than let the window show through.
		if n == theme.ColorNameHover {
			n = colorNameListHover
		}
		if systemColors != nil && !l.forced {
			return blend(l.everythingxTheme.Color(n, v), systemColors.list)
		}
	}
	return l.everythingxTheme.Color(n, v)
}

// blend draws the translucent colour over on the opaque colour under.
func blend(over color.Color, under color.NRGBA) color.NRGBA {
	o := color.NRGBAModel.Convert(over).(color.NRGBA)
	mix := func(o8, u8 uint8) uint8 {
		return uint8((int(o8)*int(o.A) + int(u8)*(255-int(o.A))) / 255)
	}
	return color.NRGBA{R: mix(o.R, under.R), G: mix(o.G, under.G), B: mix(o.B, under.B), A: 0xff}
}

// onList gives obj the text colours that read on the list or input background.
func onList(obj fyne.CanvasObject) fyne.CanvasObject {
	return container.NewThemeOverride(obj, listTheme{appTheme})
}

// menuTheme is the theme of the results' right-click menu. Fyne sizes a menu
// row from the inner padding alone, 8px above and below the text, which makes
// its menus half again as tall as a GTK or macOS one. This wraps the app's
// theme, so the font, text size and colours still follow the preferences, and
// changes only what a menu draws with: tighter rows, a highlight that fills
// the row, and a neutral grey for it rather than the accent tint.
type menuTheme struct {
	fyne.Theme
}

// Menu sizes. Rows are the text plus menuRowPadding above and below; the icon
// slot is wider than the 16px glyph drawn in it (see padMenuIcon), which
// leaves room either side of the icon without making the rows taller.
const (
	menuRowPadding = 4
	menuIconSlot   = 24
	menuIconGlyph  = 16

	// menuTrailingSpace is added to the menu's width, after its longest label.
	menuTrailingSpace = 20
)

var (
	menuHoverLight = color.NRGBA{A: 0x1a}
	menuHoverDark  = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0x1f}
)

func (m menuTheme) Size(n fyne.ThemeSizeName) float32 {
	switch n {
	case theme.SizeNameInnerPadding:
		return menuRowPadding
	case theme.SizeNamePadding:
		// Only insets the highlight within its row; the gap between rows is
		// the app theme's padding, which the menu's layout reads directly.
		return 0
	case theme.SizeNameInlineIcon:
		// Scale with the text, as the app's own icons do.
		return menuIconSlot * m.Theme.Size(theme.SizeNameText) / theme.DefaultTheme().Size(theme.SizeNameText)
	}
	return m.Theme.Size(n)
}

func (m menuTheme) Color(n fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	if n == theme.ColorNameFocus {
		if th, ok := m.Theme.(*everythingxTheme); ok {
			v = th.Variant()
		}
		if v == theme.VariantDark {
			return menuHoverDark
		}
		return menuHoverLight
	}
	return m.Theme.Color(n, v)
}

func (m menuTheme) Icon(n fyne.ThemeIconName) fyne.Resource {
	if n == theme.IconNameMenuExpand {
		return padMenuIcon(m.Theme.Icon(n))
	}
	return m.Theme.Icon(n)
}
