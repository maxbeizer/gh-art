package main

import (
	"fmt"
	"io"
	"math/rand"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	minTopPad     = 2
	revealBudget  = 6 * time.Second
	fadeTierPause = 800 * time.Millisecond
)

// Density tiers for the fade style: heaviest characters appear first.
var fadeTiers = []string{"#@", "&%$SW", "?*+;:,."}

// write puts text on screen starting at (row, col), 1-based.
type write struct {
	row, col int
	text     string
}

// step is a batch of writes followed by a pause. A reveal can be cancelled
// between steps, never inside one.
type step struct {
	writes []write
	pause  time.Duration
}

// frame is an artwork laid out for a terminal size: where every art and info
// character lands on screen. Columns are counted in runes.
type frame struct {
	width int
	top   int // blank rows above the art
	art   [][]rune
	info  []string
}

func layout(a Artwork, width, height int) frame {
	var art [][]rune
	for _, line := range strings.Split(strings.Trim(a.Art, "\n"), "\n") {
		art = append(art, []rune(line))
	}
	info := []string{
		fmt.Sprintf("%s — %s (%s)", a.Artist, a.Title, a.Year),
		a.URL,
	}
	// Art, a blank separator, then the info lines, centred vertically.
	top := max((height-(len(art)+len(info)+1))/2, minTopPad)
	return frame{width: width, top: top, art: art, info: info}
}

func (f frame) indent(n int) int {
	if n >= f.width {
		return 0
	}
	return (f.width - n) / 2
}

func (f frame) artRow(i int) int { return f.top + i + 1 }

func (f frame) infoRow() int { return f.top + len(f.art) + 2 }

// rows returns the frame as text, one string per screen row starting at the
// first art row.
func (f frame) rows() []string {
	var out []string
	for _, line := range f.art {
		out = append(out, strings.Repeat(" ", f.indent(len(line)))+string(line))
	}
	out = append(out, "")
	for _, line := range f.info {
		out = append(out, strings.Repeat(" ", f.indent(utf8.RuneCountInString(line)))+line)
	}
	return out
}

// cells returns one write per art character, spaces included, in reading order.
func (f frame) cells() []write {
	var out []write
	for i, line := range f.art {
		pad := f.indent(len(line))
		for j, ch := range line {
			out = append(out, write{f.artRow(i), pad + j + 1, string(ch)})
		}
	}
	return out
}

func (f frame) inked() []write {
	var out []write
	for _, c := range f.cells() {
		if c.text != " " {
			out = append(out, c)
		}
	}
	return out
}

// infoWrites draws the info lines. Each ends with a newline rather than
// relying on the next cursor move, so that info reaching the bottom of the
// terminal scrolls into view instead of piling up on the last row.
func (f frame) infoWrites() []write {
	var out []write
	for i, line := range f.info {
		pad := strings.Repeat(" ", f.indent(utf8.RuneCountInString(line)))
		out = append(out, write{f.infoRow() + i, 1, pad + line + "\r\n"})
	}
	return out
}

// blankInfo erases the info lines and the row below them.
func (f frame) blankInfo() []write {
	var out []write
	for i := 0; i <= len(f.info); i++ {
		out = append(out, write{f.infoRow() + i, 1, strings.Repeat(" ", f.width)})
	}
	return out
}

// grid maps each art screen row to its characters by column, clipped to the
// terminal width.
func (f frame) grid() map[int][]rune {
	out := map[int][]rune{}
	for i, line := range f.art {
		row := []rune(strings.Repeat(" ", f.indent(len(line))) + string(line))
		if len(row) > f.width {
			row = row[:f.width]
		}
		out[f.artRow(i)] = row
	}
	return out
}

// pace spreads n steps across the reveal budget.
func pace(n int) time.Duration {
	return max(time.Duration(int(revealBudget.Milliseconds())/max(n, 1))*time.Millisecond, time.Millisecond)
}

func paced(cells []write, delay time.Duration) []step {
	steps := make([]step, len(cells))
	for i, c := range cells {
		steps[i] = step{writes: []write{c}, pause: delay}
	}
	return steps
}

// revealSteps returns the ordered steps that draw a in the given style on a
// terminal of the given size. prev is the artwork currently on screen, if
// any; only the flip style uses it. Unknown styles reveal as typewriter.
func revealSteps(a Artwork, prev *Artwork, style string, width, height int) []step {
	f := layout(a, width, height)
	switch style {
	case "random":
		return randomSteps(f)
	case "fade":
		return fadeSteps(f)
	case "flip":
		if prev == nil {
			return flipSteps(f, nil)
		}
		p := layout(*prev, width, height)
		return flipSteps(f, &p)
	default:
		return typewriterSteps(f)
	}
}

func typewriterSteps(f frame) []step {
	cells := f.cells()
	steps := paced(cells, min(pace(len(cells)), 5*time.Millisecond))
	return append(steps, step{writes: f.infoWrites()})
}

func randomSteps(f frame) []step {
	cells := f.inked()
	rand.Shuffle(len(cells), func(i, j int) { cells[i], cells[j] = cells[j], cells[i] })
	steps := paced(cells, pace(len(cells)))
	return append(steps, step{writes: f.infoWrites()})
}

func fadeSteps(f frame) []step {
	tiers := make([][]write, len(fadeTiers))
	var rest []write
cells:
	for _, c := range f.inked() {
		for t, tier := range fadeTiers {
			if strings.Contains(tier, c.text) {
				tiers[t] = append(tiers[t], c)
				continue cells
			}
		}
		rest = append(rest, c)
	}

	var steps []step
	for _, tier := range tiers {
		steps = append(steps, step{writes: tier, pause: fadeTierPause})
	}
	return append(steps, step{writes: append(rest, f.infoWrites()...)})
}

// flipSteps morphs the previous frame into f in place: only cells that differ
// are rewritten, in random order.
func flipSteps(f frame, prev *frame) []step {
	var steps []step
	old := map[int][]rune{}
	first, last := f.artRow(0), f.artRow(len(f.art)-1)
	if prev != nil {
		// Clear old info lines up front so they don't linger during the flip.
		steps = append(steps, step{writes: prev.blankInfo()})
		old = prev.grid()
		first = min(first, prev.artRow(0))
		last = max(last, prev.artRow(len(prev.art)-1))
	}
	cur := f.grid()

	at := func(row []rune, col int) rune {
		if col < len(row) {
			return row[col]
		}
		return ' '
	}

	var tiles []write
	for r := first; r <= last; r++ {
		for j := 0; j < f.width; j++ {
			if ch := at(cur[r], j); ch != at(old[r], j) {
				tiles = append(tiles, write{r, j + 1, string(ch)})
			}
		}
	}
	rand.Shuffle(len(tiles), func(i, j int) { tiles[i], tiles[j] = tiles[j], tiles[i] })

	steps = append(steps, paced(tiles, pace(len(tiles)))...)
	return append(steps, step{writes: append(f.blankInfo(), f.infoWrites()...)})
}

// play performs steps on w, stopping before the next step once stopCh is closed.
func play(w io.Writer, steps []step, stopCh <-chan struct{}) {
	for _, s := range steps {
		if stopped(stopCh) {
			return
		}
		for _, wr := range s.writes {
			fmt.Fprintf(w, "\033[%d;%dH%s", wr.row, wr.col, wr.text)
		}
		if s.pause > 0 {
			pause(stopCh, s.pause)
		}
	}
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
