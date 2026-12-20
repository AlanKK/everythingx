package main

import (
	"slices"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// Theme modes. themeSystem follows the desktop's light or dark setting.
const (
	themeSystem = "system"
	themeLight  = "light"
	themeDark   = "dark"
)

// Densities: how tightly rows and controls are packed.
const (
	densityCompact     = "compact"
	densityComfortable = "comfortable"
)

// resultLimits are the choices for the maximum number of results. Every
// result is stat'ed to fill in its size and date, so the top end is kept to
// what that can do while typing.
var resultLimits = []int{100, 500, 1000, 5000, 10000}

// textScale is a text size choice, as a multiple of Fyne's text size.
type textScale struct {
	label string
	scale float64
}

var textScales = []textScale{
	{"Small", 0.85},
	{"Default", 1},
	{"Large", 1.15},
	{"Larger", 1.3},
}

// numColumns is the number of columns in the results table.
const numColumns = len(headerTitles)

// defaultColumnWidths are the results table's column widths before the user
// drags them: Name, Path, Size, Last Modified. Size fits the widest size
// label, a decimal one such as "999.9kB".
var defaultColumnWidths = [numColumns]float32{400, 590, 80, 190}

// appPrefs holds the user's preferences. Read and written on the UI thread
// only; code running elsewhere is handed the values it needs (see
// searchOptions).
type appPrefs struct {
	Theme      string // themeSystem, themeLight or themeDark
	Accent     string // a name from accentColors, or "" for Fyne's default
	MatchColor string // a name from accentColors, or "" for the default orange
	TextScale  float64
	Font       string // fontSystem, fontFyne or fontMono
	Density    string // densityCompact or densityComfortable

	ResultLimit  int
	ShowHidden   bool
	DecimalSizes bool
	ISODates     bool // "2026-11-23 14:23" rather than "Nov 23 2026 14:23"

	// ExitOnClose quits the app when the main window is closed, instead of
	// hiding it to the tray. CloseOnEscape closes the main window on Escape;
	// with both on, Escape quits.
	ExitOnClose   bool
	CloseOnEscape bool

	// RememberLayout keeps the column widths and sort order across launches.
	RememberLayout bool
	ColumnWidths   [numColumns]float32 // 0 means the default width
	ColumnTextSize float32             // the text size ColumnWidths were set at, 0 if not known
	SortCol        int                 // a column; the results are always sorted by one
	SortAsc        bool
}

func defaultPrefs() appPrefs {
	return appPrefs{
		Theme:          themeSystem,
		TextScale:      1,
		Font:           fontSystem,
		Density:        densityCompact,
		ResultLimit:    1000,
		ShowHidden:     true,
		RememberLayout: true,
		SortCol:        0, // Name, as file managers sort
		SortAsc:        true,
	}
}

// prefs is the live set of preferences. UI thread only.
var prefs = defaultPrefs()

// Preference keys, as stored by fyne.Preferences.
const (
	keyTheme          = "theme"
	keyAccent         = "accentColor"
	keyMatchColor     = "matchColor"
	keyTextScale      = "textScale"
	keyFont           = "font"
	keyDensity        = "density"
	keyISODates       = "isoDates"
	keyResultLimit    = "resultLimit"
	keyShowHidden     = "showHidden"
	keyDecimalSizes   = "decimalSizes"
	keyExitOnClose    = "exitOnClose"
	keyCloseOnEscape  = "closeOnEscape"
	keyRememberLayout = "rememberLayout"
	keyColumnWidths   = "columnWidths"
	keyColumnTextSize = "columnTextSize"
	keySortCol        = "sortColumn"
	keySortAsc        = "sortAscending"
)

// loadPrefs reads the stored preferences, falling back to the default for
// anything missing or out of range (a hand-edited or older preferences file).
func loadPrefs(store fyne.Preferences) appPrefs {
	d := defaultPrefs()
	p := appPrefs{
		Theme:          store.StringWithFallback(keyTheme, d.Theme),
		Accent:         store.StringWithFallback(keyAccent, d.Accent),
		MatchColor:     store.StringWithFallback(keyMatchColor, d.MatchColor),
		TextScale:      store.FloatWithFallback(keyTextScale, d.TextScale),
		Font:           store.StringWithFallback(keyFont, d.Font),
		Density:        store.StringWithFallback(keyDensity, d.Density),
		ResultLimit:    store.IntWithFallback(keyResultLimit, d.ResultLimit),
		ShowHidden:     store.BoolWithFallback(keyShowHidden, d.ShowHidden),
		DecimalSizes:   store.BoolWithFallback(keyDecimalSizes, d.DecimalSizes),
		ISODates:       store.BoolWithFallback(keyISODates, d.ISODates),
		ExitOnClose:    store.BoolWithFallback(keyExitOnClose, d.ExitOnClose),
		CloseOnEscape:  store.BoolWithFallback(keyCloseOnEscape, d.CloseOnEscape),
		RememberLayout: store.BoolWithFallback(keyRememberLayout, d.RememberLayout),
		SortCol:        store.IntWithFallback(keySortCol, d.SortCol),
		SortAsc:        store.BoolWithFallback(keySortAsc, d.SortAsc),
	}

	if p.Theme != themeLight && p.Theme != themeDark {
		p.Theme = themeSystem
	}
	if _, ok := accentColor(p.Accent); !ok {
		p.Accent = d.Accent
	}
	if _, ok := accentColor(p.MatchColor); !ok {
		p.MatchColor = d.MatchColor
	}
	if !slices.ContainsFunc(textScales, func(s textScale) bool { return s.scale == p.TextScale }) {
		p.TextScale = d.TextScale
	}
	if !slices.Contains(fontChoices, p.Font) {
		p.Font = d.Font
	}
	if p.Density != densityComfortable {
		p.Density = densityCompact
	}
	if !slices.Contains(resultLimits, p.ResultLimit) {
		p.ResultLimit = d.ResultLimit
	}
	// -1 was the database order, which earlier versions offered and stored.
	if p.SortCol < 0 || p.SortCol >= numColumns {
		p.SortCol = d.SortCol
	}
	for i, w := range store.FloatList(keyColumnWidths) {
		if i < numColumns && w > 0 {
			p.ColumnWidths[i] = float32(w)
		}
	}
	p.ColumnTextSize = float32(store.Float(keyColumnTextSize))
	return p
}

// save writes every preference to store.
func (p appPrefs) save(store fyne.Preferences) {
	store.SetString(keyTheme, p.Theme)
	store.SetString(keyAccent, p.Accent)
	store.SetString(keyMatchColor, p.MatchColor)
	store.SetFloat(keyTextScale, p.TextScale)
	store.SetString(keyFont, p.Font)
	store.SetString(keyDensity, p.Density)
	store.SetInt(keyResultLimit, p.ResultLimit)
	store.SetBool(keyShowHidden, p.ShowHidden)
	store.SetBool(keyDecimalSizes, p.DecimalSizes)
	store.SetBool(keyISODates, p.ISODates)
	store.SetBool(keyExitOnClose, p.ExitOnClose)
	store.SetBool(keyCloseOnEscape, p.CloseOnEscape)
	store.SetBool(keyRememberLayout, p.RememberLayout)
	widths := make([]float64, numColumns)
	for i, w := range p.ColumnWidths {
		widths[i] = float64(w)
	}
	store.SetFloatList(keyColumnWidths, widths)
	store.SetFloat(keyColumnTextSize, float64(p.ColumnTextSize))
	store.SetInt(keySortCol, p.SortCol)
	store.SetBool(keySortAsc, p.SortAsc)
}

// baseTextSize is Fyne's text size, which defaultColumnWidths are set for.
func baseTextSize() float32 {
	return theme.DefaultTheme().Size(theme.SizeNameText)
}

// textSize is the size text is drawn at with these preferences, which depends
// on the desktop's font as well as the text scale.
func (p appPrefs) textSize() float32 {
	var th everythingxTheme
	th.setPrefs(p)
	return th.Size(theme.SizeNameText)
}

// columnWidth is the width to give column col: the remembered one, if there
// is one and layout is remembered, else the default. Either is fitted to the
// text size (see fitColumnWidths), which for a remembered width may have
// changed since, with the desktop's font.
func (p appPrefs) columnWidth(col int) float32 {
	if p.RememberLayout && p.ColumnWidths[col] > 0 {
		setAt := p.ColumnTextSize
		if setAt <= 0 {
			// Versions that didn't store it drew with Fyne's size, scaled.
			setAt = baseTextSize() * float32(p.TextScale)
		}
		return fitColumnWidths(p.ColumnWidths, p.textSize()/setAt)[col]
	}
	return fitColumnWidths(defaultColumnWidths, p.textSize()/baseTextSize())[col]
}

// minPathWidth is as narrow as fitColumnWidths makes the Path column.
const minPathWidth = 200

// fitColumnWidths adjusts widths set at one text size for a size ratio times
// as large. Size and Last Modified hold text of a fixed length, which has to
// fit, so they scale with the text. Path gives up (or takes back) the
// difference, so the table keeps its overall width and those columns stay on
// screen; a long path truncates with an ellipsis anyway. Name keeps its width.
func fitColumnWidths(widths [numColumns]float32, ratio float32) [numColumns]float32 {
	if ratio == 1 {
		return widths // keep a Path column dragged below minPathWidth
	}
	var grown float32
	for _, col := range []int{2, 3} {
		w := widths[col] * ratio
		grown += w - widths[col]
		widths[col] = w
	}
	widths[1] = max(widths[1]-grown, minPathWidth)
	return widths
}

// searchOptions are the preferences a search needs, copied on the UI thread
// so the search goroutine never reads prefs.
type searchOptions struct {
	limit        int
	showHidden   bool
	decimalSizes bool
	isoDates     bool
}

func (p appPrefs) searchOptions() searchOptions {
	return searchOptions{
		limit:        p.ResultLimit,
		showHidden:   p.ShowHidden,
		decimalSizes: p.DecimalSizes,
		isoDates:     p.ISODates,
	}
}

// savePrefs stores prefs in the app's preferences. UI thread only.
func savePrefs() {
	prefs.save(fyne.CurrentApp().Preferences())
}
