package main

import (
	"image"
	"image/color"
	"strings"
	"testing"
)

// gradient is black on the left edge and white on the right.
func gradient(w, h int) image.Image {
	img := image.NewGray(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetGray(x, y, color.Gray{Y: uint8(x * 255 / (w - 1))})
		}
	}
	return img
}

func TestRenderMapsBrightnessToDensity(t *testing.T) {
	img := gradient(240, 120)
	rows := render(img, img.Bounds(), 24, 40, false)

	if len(rows) != 6 { // 120/240 * 24 columns * 0.5 cell aspect
		t.Fatalf("got %d rows, want 6", len(rows))
	}
	for _, row := range rows {
		if len(row) != 24 {
			t.Fatalf("row %q is %d wide, want 24", row, len(row))
		}
		if row[0] != ' ' || row[len(row)-1] != '@' {
			t.Errorf("row %q should run from blank (dark) to '@' (bright)", row)
		}
		for i := 1; i < len(row); i++ {
			if strings.IndexByte(ramp, row[i]) < strings.IndexByte(ramp, row[i-1]) {
				t.Errorf("row %q gets less dense at column %d", row, i)
			}
		}
	}
}

func TestRenderInvert(t *testing.T) {
	img := gradient(240, 120)
	rows := render(img, img.Bounds(), 24, 40, true)
	if rows[0][0] != '@' || rows[0][23] != ' ' {
		t.Errorf("inverted row %q should run from '@' to blank", rows[0])
	}
}

func TestRenderRespectsMaxHeight(t *testing.T) {
	img := gradient(100, 400) // tall: the height limit decides the size
	rows := render(img, img.Bounds(), 80, 40, false)
	if len(rows) != 40 || len(rows[0]) != 20 {
		t.Errorf("got %d x %d, want 20 x 40", len(rows[0]), len(rows))
	}
}

func TestCropBounds(t *testing.T) {
	got := cropBounds(image.Rect(0, 0, 200, 100), 10)
	if want := image.Rect(20, 10, 180, 90); got != want {
		t.Errorf("cropBounds = %v, want %v", got, want)
	}
}
