package render

import (
	"math"

	"github.com/go-text/typesetting/font"
)

// hintAnchor maps an unhinted height to its drawn height, in pixels above the baseline.
type hintAnchor struct{ from, to float32 }

// hinter aligns outlines to whole pixels vertically, like FreeType's slight hinting.
type hinter []hintAnchor

// newHinter measures the face's Latin letters. scale converts font units to pixels.
func newHinter(face *font.Face, scale float32) hinter {
	// Round letters extend slightly past flat ones.
	zones := []struct {
		flat, round rune
		bottom      bool
	}{
		{'p', 'g', true},
		{'x', 'o', true},
		{'x', 'o', false},
		{'H', 'O', false},
		{'d', 'f', false},
	}

	var h hinter
	add := func(from, to float32) {
		if n := len(h); n > 0 {
			if from <= h[n-1].from {
				return
			}
			to = max32(to, h[n-1].to) // keeps outlines from folding over
		}
		h = append(h, hintAnchor{from, to})
	}
	for _, z := range zones {
		flat, ok := glyphEdge(face, z.flat, z.bottom)
		if !ok {
			return nil // no Latin letters: emoji or symbol font
		}
		round, ok := glyphEdge(face, z.round, z.bottom)
		if !ok {
			return nil
		}
		flat *= scale
		round *= scale
		fitted := float32(math.Round(float64(flat)))

		// Overshoot below half a pixel blurs the edge.
		over := round - flat
		if over > -0.5 && over < 0.5 {
			over = 0
		}
		if z.bottom {
			if round < flat {
				add(round, fitted+over)
			}
			add(flat, fitted)
		} else {
			add(flat, fitted)
			if round > flat {
				add(round, fitted+over)
			}
		}
	}
	return h
}

// glyphEdge returns the top or bottom of a glyph in font units.
func glyphEdge(face *font.Face, r rune, bottom bool) (float32, bool) {
	gid, ok := face.NominalGlyph(r)
	if !ok {
		return 0, false
	}
	ext, ok := face.GlyphExtents(gid)
	if !ok {
		return 0, false
	}
	if bottom {
		return ext.YBearing + ext.Height, true
	}
	return ext.YBearing, true
}

// fit returns the drawn height for y, in pixels above the baseline.
func (h hinter) fit(y float32) float32 {
	if len(h) == 0 {
		return y
	}
	if y <= h[0].from {
		return y - h[0].from + h[0].to
	}
	for i := 1; i < len(h); i++ {
		if a, b := h[i-1], h[i]; y <= b.from {
			return a.to + (y-a.from)*(b.to-a.to)/(b.from-a.from)
		}
	}
	last := h[len(h)-1]
	return y - last.from + last.to
}

// outline returns a fitted copy: the face may reuse o.
func (h hinter) outline(o font.GlyphOutline, scale float32) font.GlyphOutline {
	if len(h) == 0 {
		return o
	}
	segments := append(o.Segments[:0:0], o.Segments...)
	for i := range segments {
		for j := range segments[i].Args {
			p := &segments[i].Args[j]
			p.Y = h.fit(p.Y*scale) / scale
		}
	}
	o.Segments = segments
	return o
}

func max32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}
