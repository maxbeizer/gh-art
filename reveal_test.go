package main

import (
	"bytes"
	"strings"
	"testing"
	"unicode/utf8"
)

const testWidth, testHeight = 60, 20

var (
	small = Artwork{Name: "small", Title: "Small", Artist: "A", Year: "1", URL: "https://example.com/s",
		Art: "#@ .\n &% \n?  S"}
	large = Artwork{Name: "large", Title: "A Much Longer Title", Artist: "Somebody Else", Year: "1900", URL: "https://example.com/large",
		Art: "##########\n@ @ @ @ @ \n.........\n&&&&&&&&&&&&\nxxxxxxxxxx\n  ++  ++  "}
)

// screen is what a terminal would show: visible characters by (row, col).
type screen map[[2]int]rune

func (s screen) apply(steps []step) screen {
	for _, st := range steps {
		for _, w := range st.writes {
			col := w.col
			for _, ch := range strings.TrimSuffix(w.text, "\r\n") {
				if ch == ' ' {
					delete(s, [2]int{w.row, col})
				} else {
					s[[2]int{w.row, col}] = ch
				}
				col++
			}
		}
	}
	return s
}

// drawn is the screen an instant draw of the artwork produces.
func drawn(a Artwork) screen {
	f := layout(a, testWidth, testHeight)
	s := screen{}
	for i, row := range f.rows() {
		s.apply([]step{{writes: []write{{f.artRow(i), 1, row}}}})
	}
	return s
}

func diff(t *testing.T, got, want screen) {
	t.Helper()
	for pos, ch := range want {
		if got[pos] != ch {
			t.Errorf("at %v: got %q, want %q", pos, got[pos], ch)
		}
	}
	for pos, ch := range got {
		if _, ok := want[pos]; !ok {
			t.Errorf("at %v: remnant %q", pos, ch)
		}
	}
}

func TestEveryStyleEndsOnTheDrawnArtwork(t *testing.T) {
	for _, style := range []string{"typewriter", "random", "fade", "flip", "unknown"} {
		t.Run(style, func(t *testing.T) {
			got := screen{}.apply(revealSteps(large, nil, style, testWidth, testHeight))
			diff(t, got, drawn(large))
		})
	}
}

func TestFlipMorphsPreviousArtworkWithoutRemnants(t *testing.T) {
	tests := []struct {
		name       string
		prev, next Artwork
	}{
		{"large to small", large, small},
		{"small to large", small, large},
		{"same artwork", large, large},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := drawn(tt.prev).apply(revealSteps(tt.next, &tt.prev, "flip", testWidth, testHeight))
			diff(t, got, drawn(tt.next))
		})
	}
}

func TestFlipRewritesOnlyCellsThatDiffer(t *testing.T) {
	steps := revealSteps(large, &large, "flip", testWidth, testHeight)
	for _, st := range steps[1 : len(steps)-1] {
		t.Errorf("unexpected tile %v when flipping an artwork onto itself", st.writes)
	}
}

func TestTypewriterWritesArtInReadingOrder(t *testing.T) {
	steps := revealSteps(small, nil, "typewriter", testWidth, testHeight)
	var got strings.Builder
	lastRow := 0
	for _, st := range steps[:len(steps)-1] {
		w := st.writes[0]
		if lastRow != 0 && w.row != lastRow {
			got.WriteByte('\n')
		}
		lastRow = w.row
		got.WriteString(w.text)
	}
	if got.String() != small.Art {
		t.Errorf("typewriter order = %q, want %q", got.String(), small.Art)
	}
}

func TestFadeRevealsHeaviestCharactersFirst(t *testing.T) {
	steps := revealSteps(small, nil, "fade", testWidth, testHeight)
	want := []string{"#@", "&%S", "?."}
	for i, chars := range want {
		var got []string
		for _, w := range steps[i].writes {
			got = append(got, w.text)
		}
		for _, ch := range strings.Split(chars, "") {
			if !strings.Contains(strings.Join(got, ""), ch) {
				t.Errorf("tier %d = %q, want it to contain %q", i, got, ch)
			}
		}
		if len(got) != len(chars) {
			t.Errorf("tier %d = %q, want exactly %q", i, got, chars)
		}
		if steps[i].pause != fadeTierPause {
			t.Errorf("tier %d pause = %s, want %s", i, steps[i].pause, fadeTierPause)
		}
	}
}

func TestInfoLinesAreCentredByCharacterCount(t *testing.T) {
	f := layout(small, testWidth, testHeight)
	line := f.info[0] // contains a multi-byte em dash
	want := (testWidth - utf8.RuneCountInString(line)) / 2
	row := f.rows()[len(f.art)+1]
	if got := len(row) - len(strings.TrimLeft(row, " ")); got != want {
		t.Errorf("info indent = %d, want %d", got, want)
	}
}

func TestLayoutCentresVerticallyWithMinimumTopPadding(t *testing.T) {
	// 3 art rows + separator + 2 info rows = 6
	if got := layout(small, testWidth, 20).top; got != 7 {
		t.Errorf("top = %d, want 7", got)
	}
	if got := layout(small, testWidth, 4).top; got != minTopPad {
		t.Errorf("top on a short terminal = %d, want %d", got, minTopPad)
	}
}

func TestInfoLinesEndWithNewlineSoTheyScrollIntoView(t *testing.T) {
	for _, style := range []string{"typewriter", "random", "fade", "flip"} {
		steps := revealSteps(small, nil, style, testWidth, testHeight)
		writes := steps[len(steps)-1].writes
		for _, w := range writes[len(writes)-2:] {
			if !strings.HasSuffix(w.text, "\r\n") {
				t.Errorf("%s: info write %q does not end with a newline", style, w.text)
			}
		}
	}
}

func TestPlayPositionsEachWrite(t *testing.T) {
	var out bytes.Buffer
	play(&out, []step{{writes: []write{{3, 7, "ab"}, {4, 1, ""}}}}, make(chan struct{}))
	if got, want := out.String(), "\033[3;7Hab\033[4;1H"; got != want {
		t.Errorf("play wrote %q, want %q", got, want)
	}
}

func TestPlayWritesNothingOnceStopped(t *testing.T) {
	stopCh := make(chan struct{})
	close(stopCh)
	var out bytes.Buffer
	play(&out, revealSteps(large, nil, "typewriter", testWidth, testHeight), stopCh)
	if out.Len() != 0 {
		t.Errorf("play wrote %q after stop", out.String())
	}
}
