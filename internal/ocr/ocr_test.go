// SPDX-License-Identifier: Apache-2.0

package ocr

import (
	"image"
	"image/color"
	"strings"
	"testing"
)

func TestTextAndScale(t *testing.T) {
	r := Result{Lines: []Line{{Text: "Hello world", Words: []Word{{Text: "Hello", X: 10, Y: 20, W: 40, H: 12}}}, {Text: "  "}, {Text: "Second"}}}
	if r.Text(false) != "Hello world\r\nSecond" || r.Text(true) != "Hello world Second" {
		t.Fatal(r.Text(false), r.Text(true))
	}
	r.Scale(2)
	if w := r.Lines[0].Words[0]; w.X != 5 || w.Y != 10 || w.W != 20 || w.H != 6 {
		t.Fatal(w)
	}
}

func TestScaleFor(t *testing.T) {
	for _, c := range []struct {
		w, h     int
		max      uint32
		enhanced bool
		want     float64
	}{
		{800, 200, 10000, false, 2}, {1700, 300, 10000, false, 1}, // standard, as before 1.7.4
		{800, 200, 10000, true, 3}, {1500, 300, 10000, true, 2}, {2400, 900, 10000, true, 1},
		{900, 900, 2600, true, 2600.0 / 900}, // the engine's maximum size wins
		{1900, 1900, 10000, true, 2},         // 2× stays within the pixel limit
		{5000, 3000, 4000, false, 0.8},       // large images are reduced
	} {
		if got := scaleFor(c.w, c.h, c.max, c.enhanced); got != c.want {
			t.Errorf("%+v: got %v", c, got)
		}
	}
	if k := scaleFor(1990, 1990, 10000, true); 1990*1990*k*k > maxEnhancedPixels+1 {
		t.Fatal("pixel limit", k)
	}
}

func TestResize(t *testing.T) {
	src := image.NewNRGBA(image.Rect(5, 5, 9, 9)) // transparent, one black pixel
	src.Set(6, 6, color.Black)
	std := resize(src, 3, false)
	enh := resize(src, 3, true)
	if std.Bounds().Dx() != 12 || enh.Bounds().Dy() != 12 {
		t.Fatal(std.Bounds(), enh.Bounds())
	}
	grey := func(m *image.RGBA) (n int) {
		for i := 0; i < len(m.Pix); i += 4 {
			if v := m.Pix[i]; v > 20 && v < 235 {
				n++
			}
		}
		return
	}
	if r, _, _, _ := std.At(0, 0).RGBA(); r != 0xffff {
		t.Fatal("transparent areas become white")
	}
	if grey(std) != 0 || std.RGBAAt(4, 4) != (color.RGBA{0, 0, 0, 255}) {
		t.Fatal("standard copies pixels")
	}
	if grey(enh) == 0 {
		t.Fatal("enhanced resizes smoothly")
	}
	if same := resize(src, 1, true); same.Bounds().Dx() != 4 {
		t.Fatal(same.Bounds())
	}
}

func TestResultFixPunctuation(t *testing.T) {
	r := Result{Lines: []Line{
		{Text: "zu allem. was im", Words: []Word{{Text: "zu"}, {Text: "allem."}, {Text: "was"}, {Text: "im"}}},
		{Text: "Offen für alle Betriebe.", Words: []Word{{Text: "Offen"}, {Text: "für"}, {Text: "alle"}, {Text: "Betriebe."}}},
		{Text: "nicht nur z. B. inkl. mehr. Ende.", Words: []Word{{Text: "nicht"}, {Text: "nur"}, {Text: "z."}, {Text: "B."}, {Text: "inkl."}, {Text: "mehr."}, {Text: "Ende."}}},
		{Text: "Neuer Satz (Herold-Kunden. und", Words: []Word{{Text: "Neuer"}, {Text: "Satz"}, {Text: "(Herold-Kunden."}, {Text: "und"}}},
	}}
	r.FixPunctuation()
	want := []string{"zu allem, was im", "Offen für alle Betriebe,", "nicht nur z. B. inkl. mehr. Ende.", "Neuer Satz (Herold-Kunden, und"}
	for i, l := range r.Lines {
		if l.Text != want[i] {
			t.Errorf("line %d: %q", i, l.Text)
		}
	}
	var words []string
	for _, l := range r.Lines {
		for _, w := range l.Words {
			words = append(words, w.Text)
		}
	}
	if got := strings.Join(words, " "); got != "zu allem, was im Offen für alle Betriebe, nicht nur z. B. inkl. mehr. Ende. Neuer Satz (Herold-Kunden, und" {
		t.Fatal(got)
	}
}
