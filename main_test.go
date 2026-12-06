package main

import (
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestValidateImportName(t *testing.T) {
	builtin := []Artwork{{Name: "mona-lisa"}}
	tests := []struct {
		name    string
		wantErr bool
	}{
		{"my-art", false},
		{"my_art2", false},
		{"mona-lisa", true},
		{"../../escape", true},
		{"sub/dir", true},
		{`back\slash`, true},
		{"-leading-dash", true},
		{"has space", true},
		{"", true},
	}
	for _, tt := range tests {
		err := validateImportName(tt.name, builtin)
		if (err != nil) != tt.wantErr {
			t.Errorf("validateImportName(%q) error = %v, wantErr %v", tt.name, err, tt.wantErr)
		}
	}
}

func TestPauseReturnsEarlyWhenStopped(t *testing.T) {
	stopCh := make(chan struct{})
	close(stopCh)

	start := time.Now()
	pause(stopCh, 5*time.Second)
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("pause took %s after stop; want an immediate return", elapsed)
	}
}

func TestParseArtworkFile(t *testing.T) {
	a, err := parseArtworkFile([]byte("---\nname: demo\ntitle: A Title: With Colon\nartist: Someone\nyear: 1900\nurl: https://example.org/x\n---\n\n##\n #\n\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := Artwork{Name: "demo", Title: "A Title: With Colon", Artist: "Someone", Year: "1900", URL: "https://example.org/x", Art: "##\n #"}
	if a != want {
		t.Errorf("got %+v, want %+v", a, want)
	}

	for name, data := range map[string]string{
		"no frontmatter":   "##\n",
		"unclosed":         "---\nname: demo\n##\n",
		"missing name":     "---\ntitle: T\n---\n##\n",
		"empty name value": "---\nname:\n---\n##\n",
	} {
		if _, err := parseArtworkFile([]byte(data)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestBuiltinArtworksAreComplete(t *testing.T) {
	artworks, errs := loadBuiltinArtworks()
	for _, err := range errs {
		t.Error(err)
	}
	if len(artworks) == 0 {
		t.Fatal("no built-in artworks loaded")
	}
	seen := map[string]bool{}
	for _, a := range artworks {
		if seen[a.Name] {
			t.Errorf("duplicate artwork name %q", a.Name)
		}
		seen[a.Name] = true
		if err := validateImportName(a.Name, nil); err != nil {
			t.Errorf("%s: %v", a.Name, err)
		}
		if a.Title == "" || a.Artist == "" || a.Year == "" || a.URL == "" {
			t.Errorf("%s: title, artist, year and url are all required: %+v", a.Name, a)
		}
		for i, line := range a.lines() {
			if len(line) > 120 {
				t.Errorf("%s: line %d is %d columns wide; keep artworks within 120", a.Name, i+1, len(line))
			}
			for _, r := range line {
				if r < ' ' || r > '~' {
					t.Errorf("%s: line %d contains non-printable-ASCII rune %q", a.Name, i+1, r)
					break
				}
			}
		}
	}
}

func TestLoadArtworkDirReportsBadFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("good.txt", "---\nname: good\n---\n##\n")
	write("bad.txt", "no frontmatter\n")
	write("notes.md", "ignored\n")

	artworks, errs := loadArtworkDir(os.DirFS(dir), ".")
	if len(artworks) != 1 || artworks[0].Name != "good" {
		t.Errorf("artworks = %+v, want only \"good\"", artworks)
	}
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "bad.txt") {
		t.Errorf("errs = %v, want one error naming bad.txt", errs)
	}

	if artworks, errs := loadArtworkDir(os.DirFS(dir), "missing"); artworks != nil || errs != nil {
		t.Errorf("a missing directory should load nothing quietly, got %v, %v", artworks, errs)
	}
}

func block(w, h int) Artwork {
	row := strings.Repeat("#", w)
	rows := make([]string, h)
	for i := range rows {
		rows[i] = row
	}
	return Artwork{Name: "block", Artist: "A", Title: "T", Year: "1", URL: "u", Art: strings.Join(rows, "\n")}
}

func bounds(cells []cell) (minRow, maxRow, minCol, maxCol int) {
	minRow, minCol = cells[0].row, cells[0].col
	for _, c := range cells {
		minRow, maxRow = min(minRow, c.row), max(maxRow, c.row)
		minCol, maxCol = min(minCol, c.col), max(maxCol, c.col)
	}
	return
}

func TestLayoutCentersArtThatFits(t *testing.T) {
	f := layout(block(10, 4), 40, 20)

	// 4 art rows + 1 blank + 2 caption rows = 7, centred in 20 leaves 6 above.
	minRow, maxRow, minCol, maxCol := bounds(f.art)
	if minRow != 7 || maxRow != 10 || minCol != 16 || maxCol != 25 {
		t.Errorf("art occupies rows %d-%d cols %d-%d, want rows 7-10 cols 16-25", minRow, maxRow, minCol, maxCol)
	}
	if got := f.caption[0].row; got != 12 {
		t.Errorf("caption starts on row %d, want 12 (one blank row under the art)", got)
	}
	if f.bottom != 13 {
		t.Errorf("bottom = %d, want 13", f.bottom)
	}
}

func TestLayoutShrinksArtToFitTerminal(t *testing.T) {
	const width, height = 80, 24
	f := layout(block(80, 40), width, height)

	for _, c := range append(f.art, f.caption...) {
		if c.row < 1 || c.row > height || c.col < 1 || c.col > width {
			t.Fatalf("cell %+v is outside the %dx%d terminal", c, width, height)
		}
	}
	// 21 rows are left for art, so 80x40 halves (roughly) on both axes.
	minRow, maxRow, minCol, maxCol := bounds(f.art)
	if rows, cols := maxRow-minRow+1, maxCol-minCol+1; rows != 21 || cols != 42 {
		t.Errorf("art scaled to %dx%d, want 42x21", cols, rows)
	}
	if len(f.caption) == 0 {
		t.Error("caption was dropped")
	}
}

func TestLayoutCountsRunesNotBytes(t *testing.T) {
	a := block(4, 1)
	a.Artist, a.Title, a.Year, a.URL = "é", "é", "é", "éééé"
	f := layout(a, 20, 10)

	// "é — é (é)" is 9 columns: centred in 20 it starts at column 6.
	if got := f.caption[0].col; got != 6 {
		t.Errorf("caption starts at column %d, want 6", got)
	}
	if got := centered("éééé", 10); got != "   éééé" {
		t.Errorf("centered = %q, want 3 spaces of padding", got)
	}
}

func TestScaleToFitSamplesWholePicture(t *testing.T) {
	rows := toRunes([]string{"aabb", "aabb", "ccdd", "ccdd"})
	got := scaleToFit(rows, 2, 2)
	if len(got) != 2 || string(got[0]) != "ab" || string(got[1]) != "cd" {
		t.Errorf("scaleToFit = %q, want [ab cd]", got)
	}
	if same := scaleToFit(rows, 10, 10); len(same) != 4 || string(same[0]) != "aabb" {
		t.Errorf("art that fits should be returned unchanged, got %q", same)
	}
}

func fastReveals(t *testing.T) {
	duration, tierPause := revealDuration, fadeTierPause
	revealDuration, fadeTierPause = 0, 0
	t.Cleanup(func() { revealDuration, fadeTierPause = duration, tierPause })
}

func screenText(s *screen) map[pos]rune {
	out := map[pos]rune{}
	for p, ch := range s.shown {
		out[p] = ch
	}
	return out
}

func wantText(f frame) map[pos]rune {
	out := map[pos]rune{}
	for _, c := range nonBlank(append(append([]cell{}, f.art...), f.caption...)) {
		out[c.pos] = c.ch
	}
	return out
}

func TestEveryRevealStyleEndsOnTheFullFrame(t *testing.T) {
	fastReveals(t)

	a := Artwork{Artist: "A", Title: "T", Year: "1", URL: "u", Art: "#@ S\n .:%"}
	f := layout(a, 20, 10)
	for _, style := range revealStyles {
		s := newScreen(io.Discard)
		reveal(s, f, style, make(chan struct{}))
		if got, want := screenText(s), wantText(f); !maps.Equal(got, want) {
			t.Errorf("%s: screen shows %d cells, want the frame's %d", style, len(got), len(want))
		}
	}
}

func TestFlipStartsFromWhatIsActuallyOnScreen(t *testing.T) {
	fastReveals(t)

	s := newScreen(io.Discard)
	old := layout(block(12, 6), 40, 20)
	s.draw(old)

	// A different, smaller artwork: cells of the old one must be erased.
	next := layout(Artwork{Artist: "B", Title: "U", Year: "2", URL: "v", Art: "@@\n@@"}, 40, 20)
	reveal(s, next, "flip", make(chan struct{}))

	if got, want := screenText(s), wantText(next); !maps.Equal(got, want) {
		t.Errorf("after flip the screen shows %d cells, want %d", len(got), len(want))
	}
}

func TestRevealStopsWhenCancelled(t *testing.T) {
	stopCh := make(chan struct{})
	close(stopCh)
	s := newScreen(io.Discard)
	reveal(s, layout(block(10, 4), 40, 20), "typewriter", stopCh)
	if len(s.shown) != 0 {
		t.Errorf("a cancelled reveal drew %d cells", len(s.shown))
	}
}

func TestValidateRevealStyle(t *testing.T) {
	for _, style := range revealStyles {
		if err := validateRevealStyle(style); err != nil {
			t.Errorf("%s: %v", style, err)
		}
	}
	if err := validateRevealStyle("sparkle"); err == nil {
		t.Error("expected an error for an unknown style")
	}
}
