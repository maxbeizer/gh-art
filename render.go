package main

import (
	"bufio"
	"fmt"
	"io"
	"math/rand"
	"strings"
	"time"
)

// Positions are 1-based terminal coordinates.
type pos struct{ row, col int }

type cell struct {
	pos
	ch rune
}

// frame is an artwork laid out for one terminal size: every rune with the
// screen position it belongs at.
type frame struct {
	art     []cell // reading order, spaces included
	caption []cell
	bottom  int // last screen row the frame uses
}

// layout centres an artwork and its caption in a width x height terminal,
// shrinking the art when it would not otherwise fit.
func layout(a Artwork, width, height int) frame {
	caption := a.caption()
	rows := scaleToFit(toRunes(a.lines()), width, max(height-len(caption)-1, 1))
	top := max((height-len(rows)-1-len(caption))/2, 0)

	var f frame
	for i, r := range rows {
		f.art = appendCentered(f.art, r, top+i+1, width)
	}
	for i, line := range caption {
		row := top + len(rows) + 2 + i
		if row > height {
			break
		}
		f.caption = appendCentered(f.caption, []rune(line), row, width)
	}
	f.bottom = min(top+len(rows)+1+len(caption), height)
	return f
}

func toRunes(lines []string) [][]rune {
	rows := make([][]rune, len(lines))
	for i, line := range lines {
		rows[i] = []rune(line)
	}
	return rows
}

func appendCentered(cells []cell, r []rune, row, width int) []cell {
	if len(r) > width {
		r = r[:width]
	}
	left := (width - len(r)) / 2
	for j, ch := range r {
		cells = append(cells, cell{pos{row, left + j + 1}, ch})
	}
	return cells
}

// scaleToFit returns rows unchanged when they fit in maxW x maxH, and
// otherwise samples them down by one factor on both axes so the picture keeps
// its proportions.
func scaleToFit(rows [][]rune, maxW, maxH int) [][]rune {
	artH, artW := len(rows), 0
	for _, r := range rows {
		artW = max(artW, len(r))
	}
	if artW == 0 || (artW <= maxW && artH <= maxH) {
		return rows
	}
	scale := min(float64(maxW)/float64(artW), float64(maxH)/float64(artH))
	newW := max(int(float64(artW)*scale), 1)
	newH := max(int(float64(artH)*scale), 1)

	out := make([][]rune, newH)
	for y := range out {
		src := rows[y*artH/newH]
		out[y] = make([]rune, newW)
		for x := range out[y] {
			out[y][x] = ' '
			if sx := x * artW / newW; sx < len(src) {
				out[y][x] = src[sx]
			}
		}
	}
	return out
}

// printArtwork writes an artwork as plain lines, for `show` without a reveal.
func printArtwork(w io.Writer, a Artwork, width, height int) {
	lines := a.lines()
	caption := a.caption()

	topPad := max((height-len(lines)-len(caption)-1)/2, 2)
	fmt.Fprint(w, strings.Repeat("\n", topPad))
	for _, line := range lines {
		fmt.Fprintln(w, centered(line, width))
	}
	fmt.Fprintln(w)
	for _, line := range caption {
		fmt.Fprintln(w, centered(line, width))
	}
}

func centered(line string, width int) string {
	n := len([]rune(line))
	if n >= width {
		return line
	}
	return strings.Repeat(" ", (width-n)/2) + line
}

// screen writes cells to the terminal and remembers what it has drawn, so a
// transition can start from what is really on screen, including a reveal that
// was cancelled half way. It is not safe for concurrent use.
type screen struct {
	out     *bufio.Writer
	shown   map[pos]rune // non-blank cells currently displayed
	caption []cell
}

func newScreen(w io.Writer) *screen {
	return &screen{out: bufio.NewWriter(w), shown: map[pos]rune{}}
}

func (s *screen) flush() { _ = s.out.Flush() }

func (s *screen) clear() {
	fmt.Fprint(s.out, "\033[2J\033[H")
	s.shown = map[pos]rune{}
	s.caption = nil
	s.flush()
}

func (s *screen) put(c cell) {
	fmt.Fprintf(s.out, "\033[%d;%dH%c", c.row, c.col, c.ch)
	if c.ch == ' ' {
		delete(s.shown, c.pos)
	} else {
		s.shown[c.pos] = c.ch
	}
}

func (s *screen) putCaption(cells []cell) {
	for _, c := range cells {
		s.put(c)
	}
	s.caption = cells
	s.flush()
}

func (s *screen) eraseCaption() {
	for _, c := range s.caption {
		s.put(cell{c.pos, ' '})
	}
	s.caption = nil
	s.flush()
}

// draw replaces the screen contents with f in one step.
func (s *screen) draw(f frame) {
	s.clear()
	for _, c := range nonBlank(f.art) {
		s.put(c)
	}
	s.putCaption(f.caption)
}

// diff returns the cells that must change to turn the screen into target.
func (s *screen) diff(target []cell) []cell {
	want := map[pos]rune{}
	for _, c := range nonBlank(target) {
		want[c.pos] = c.ch
	}
	var tiles []cell
	for p, ch := range want {
		if s.shown[p] != ch {
			tiles = append(tiles, cell{p, ch})
		}
	}
	for p := range s.shown {
		if _, ok := want[p]; !ok {
			tiles = append(tiles, cell{p, ' '})
		}
	}
	return tiles
}

func nonBlank(cells []cell) []cell {
	var out []cell
	for _, c := range cells {
		if c.ch != ' ' {
			out = append(out, c)
		}
	}
	return out
}

var revealStyles = []string{"typewriter", "random", "fade", "flip"}

func validateRevealStyle(style string) error {
	for _, s := range revealStyles {
		if s == style {
			return nil
		}
	}
	return fmt.Errorf("unknown --reveal-style %q (choose one of: %s)", style, strings.Join(revealStyles, ", "))
}

// Reveal timing. Variables rather than constants so tests can shorten them.
var (
	// Animations aim to finish in about this long whatever the art's size.
	revealDuration = 6 * time.Second
	fadeTierPause  = 800 * time.Millisecond
)

// Density tiers for the fade style: heaviest characters appear first.
var fadeTiers = []string{"#@", "%S", "?*+"}

// reveal draws f progressively and returns early if stopCh is closed. Every
// style except flip expects a cleared screen; flip morphs whatever is shown.
func reveal(s *screen, f frame, style string, stopCh <-chan struct{}) {
	switch style {
	case "random":
		cells := nonBlank(f.art)
		shuffle(cells)
		animate(s, cells, stepDelay(len(cells)), stopCh)
	case "fade":
		revealFade(s, f, stopCh)
	case "flip":
		s.eraseCaption()
		tiles := s.diff(f.art)
		shuffle(tiles)
		animate(s, tiles, stepDelay(len(tiles)), stopCh)
	default:
		animate(s, f.art, min(stepDelay(len(f.art)), 5*time.Millisecond), stopCh)
	}
	if !stopped(stopCh) {
		s.putCaption(f.caption)
	}
}

func revealFade(s *screen, f frame, stopCh <-chan struct{}) {
	remaining := nonBlank(f.art)
	for _, tier := range fadeTiers {
		if stopped(stopCh) {
			return
		}
		var later []cell
		for _, c := range remaining {
			if strings.ContainsRune(tier, c.ch) {
				s.put(c)
			} else {
				later = append(later, c)
			}
		}
		remaining = later
		s.flush()
		pause(stopCh, fadeTierPause)
	}
	if stopped(stopCh) {
		return
	}
	for _, c := range remaining {
		s.put(c)
	}
	s.flush()
}

func animate(s *screen, cells []cell, delay time.Duration, stopCh <-chan struct{}) {
	for _, c := range cells {
		if stopped(stopCh) {
			return
		}
		s.put(c)
		s.flush()
		pause(stopCh, delay)
	}
}

func stepDelay(steps int) time.Duration {
	return max(revealDuration/time.Duration(max(steps, 1)), time.Millisecond)
}

func shuffle(cells []cell) {
	rand.Shuffle(len(cells), func(i, j int) {
		cells[i], cells[j] = cells[j], cells[i]
	})
}

// pause sleeps for d, returning early if stopCh is closed.
func pause(stopCh <-chan struct{}, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-stopCh:
	case <-t.C:
	}
}

func stopped(stopCh <-chan struct{}) bool {
	select {
	case <-stopCh:
		return true
	default:
		return false
	}
}
