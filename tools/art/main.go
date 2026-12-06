// Command art converts an image into a gh-art artwork file.
//
//	go run ./tools/art -img wave.jpg -name great-wave -title "The Great Wave" \
//	    -artist "Katsushika Hokusai" -year 1831 -url https://example.org/wave
package main

import (
	"flag"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ramp runs from darkest to brightest. Artworks are shown on dark terminals,
// so bright areas of the picture get the densest characters.
const ramp = " .,:;+*?%S#@"

// Terminal cells are roughly twice as tall as they are wide.
const cellAspect = 0.5

func main() {
	img := flag.String("img", "", "source image (JPEG or PNG)")
	name := flag.String("name", "", "artwork name, as used by `gh art show <name>`")
	title := flag.String("title", "", "artwork title")
	artist := flag.String("artist", "", "artist")
	year := flag.String("year", "", "year")
	url := flag.String("url", "", "reference URL")
	width := flag.Int("width", 80, "maximum columns")
	height := flag.Int("height", 40, "maximum rows")
	crop := flag.Float64("crop", 0, "percentage to trim from every edge, e.g. to drop a frame")
	invert := flag.Bool("invert", false, "map dark areas to dense characters (for line drawings on light paper)")
	out := flag.String("out", "", "output file (default artworks/<name>.txt)")
	force := flag.Bool("force", false, "overwrite the output file if it exists")
	flag.Parse()

	if err := run(*img, *name, *title, *artist, *year, *url, *out, *width, *height, *crop, *invert, *force); err != nil {
		fmt.Fprintln(os.Stderr, "art:", err)
		os.Exit(1)
	}
}

func run(imgPath, name, title, artist, year, url, out string, width, height int, crop float64, invert, force bool) error {
	if imgPath == "" || name == "" {
		return fmt.Errorf("-img and -name are required")
	}
	if width < 1 || height < 1 {
		return fmt.Errorf("-width and -height must be at least 1")
	}
	if crop < 0 || crop >= 50 {
		return fmt.Errorf("-crop must be between 0 and 50")
	}
	if out == "" {
		out = filepath.Join("artworks", name+".txt")
	}
	if _, err := os.Stat(out); err == nil && !force {
		return fmt.Errorf("%s already exists (use -force to overwrite)", out)
	}

	f, err := os.Open(imgPath)
	if err != nil {
		return err
	}
	defer f.Close()
	src, _, err := image.Decode(f)
	if err != nil {
		return fmt.Errorf("decoding %s: %w", imgPath, err)
	}

	rows := render(src, cropBounds(src.Bounds(), crop), width, height, invert)
	content := fmt.Sprintf("---\nname: %s\ntitle: %s\nartist: %s\nyear: %s\nurl: %s\n---\n%s\n",
		name, title, artist, year, url, strings.Join(rows, "\n"))
	if err := os.WriteFile(out, []byte(content), 0o644); err != nil {
		return err
	}
	fmt.Printf("Wrote %s (%d x %d)\n", out, len(rows[0]), len(rows))
	return nil
}

func cropBounds(b image.Rectangle, percent float64) image.Rectangle {
	dx := int(float64(b.Dx()) * percent / 100)
	dy := int(float64(b.Dy()) * percent / 100)
	return image.Rect(b.Min.X+dx, b.Min.Y+dy, b.Max.X-dx, b.Max.Y-dy)
}

// render converts the area b of img into at most maxW x maxH characters,
// keeping the picture's proportions.
func render(img image.Image, b image.Rectangle, maxW, maxH int, invert bool) []string {
	iw, ih := b.Dx(), b.Dy()
	w := maxW
	h := max(int(float64(ih)/float64(iw)*float64(w)*cellAspect+0.5), 1)
	if h > maxH {
		h = maxH
		w = max(int(float64(iw)/float64(ih)*float64(h)/cellAspect+0.5), 1)
	}

	// Average the luminance of the pixels under each character cell.
	lum := make([]float64, w*h)
	for y := 0; y < h; y++ {
		y0, y1 := b.Min.Y+y*ih/h, b.Min.Y+(y+1)*ih/h
		for x := 0; x < w; x++ {
			x0, x1 := b.Min.X+x*iw/w, b.Min.X+(x+1)*iw/w
			var sum float64
			n := 0
			for py := y0; py < max(y1, y0+1); py++ {
				for px := x0; px < max(x1, x0+1); px++ {
					r, g, bl, a := img.At(px, py).RGBA()
					// RGBA is alpha-premultiplied; adding the uncovered
					// fraction composites the pixel over white.
					sum += (0.2126*float64(r)+0.7152*float64(g)+0.0722*float64(bl))/0xffff + 1 - float64(a)/0xffff
					n++
				}
			}
			lum[y*w+x] = sum / float64(n)
		}
	}

	// Stretch contrast between the 2nd and 98th percentiles so the whole ramp
	// is used even for flat or dark pictures.
	sorted := append([]float64(nil), lum...)
	sort.Float64s(sorted)
	lo, hi := sorted[len(sorted)*2/100], sorted[len(sorted)*98/100]
	if hi-lo < 1e-6 {
		hi = lo + 1e-6
	}

	rows := make([]string, h)
	for y := range rows {
		var sb strings.Builder
		for x := 0; x < w; x++ {
			v := min(max((lum[y*w+x]-lo)/(hi-lo), 0), 1)
			if invert {
				v = 1 - v
			}
			sb.WriteByte(ramp[min(int(v*float64(len(ramp))), len(ramp)-1)])
		}
		rows[y] = sb.String()
	}
	return rows
}
