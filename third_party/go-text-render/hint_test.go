package render

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/go-text/typesetting/font"
	"golang.org/x/image/font/gofont/goregular"
)

func goRegular(t *testing.T) *font.Face {
	t.Helper()
	face, err := font.ParseTTF(bytes.NewReader(goregular.TTF))
	if err != nil {
		t.Fatal(err)
	}
	return face
}

func TestHintedEdgesAreSharp(t *testing.T) {
	face := goRegular(t)
	for _, size := range []float32{11, 12, 13, 14, 15, 17} {
		for _, s := range []string{"x", "H", "z", "E"} {
			img := image.NewAlpha(image.Rect(0, 0, 40, 40))
			r := &Renderer{FontSize: size, Color: color.Black}
			r.DrawStringAt(s, img, 5, 30, face)

			strongest := func(y int) (m uint8) {
				for x := 0; x < 40; x++ {
					if a := img.AlphaAt(x, y).A; a > m {
						m = a
					}
				}
				return m
			}
			top := 0
			for top < 30 && strongest(top) == 0 {
				top++
			}
			if a := strongest(top); a < 0x80 {
				t.Errorf("%q at %v: top row only %d/255 covered", s, size, a)
			}
			if a := strongest(30); a > 8 {
				t.Errorf("%q at %v: %d/255 spills below the baseline", s, size, a)
			}
		}
	}
}

func TestHinterIsMonotonic(t *testing.T) {
	face := goRegular(t)
	for size := float32(6); size <= 96; size++ {
		h := newHinter(face, size/float32(face.Upem()))
		if len(h) == 0 {
			t.Fatal("no heights found in a Latin font")
		}
		prev := h.fit(-size)
		for y := -size; y <= size; y += 0.05 {
			got := h.fit(y)
			if got < prev-0.001 {
				t.Fatalf("size %v: fit(%v) = %v, below %v", size, y, got, prev)
			}
			if d := got - y; d > 1 || d < -1 {
				t.Fatalf("size %v: fit(%v) = %v moves too far", size, y, got)
			}
			prev = got
		}
	}
}

func TestEmptyHinterChangesNothing(t *testing.T) {
	if got := hinter(nil).fit(3.3); got != 3.3 {
		t.Errorf("fit(3.3) = %v", got)
	}
}
