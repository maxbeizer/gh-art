package main

import (
	"bufio"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/term"
)

const (
	enterAltScreen = "\033[?1049h"
	leaveAltScreen = "\033[?1049l"
	hideCursor     = "\033[?25l"
	showCursor     = "\033[?25h"
)

// A terminal resize has no portable signal (Windows lacks SIGWINCH), so the
// screensaver polls for it.
const resizePollInterval = 250 * time.Millisecond

func termSize() (width, height int) {
	width, height, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || width <= 0 || height <= 0 {
		return 80, 24
	}
	return width, height
}

func isInteractive() bool {
	return term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
}

func runScreensaver(artworks []Artwork, interval time.Duration, animated bool, style string) error {
	if len(artworks) == 0 {
		return errors.New("no artworks available")
	}
	if !isInteractive() {
		return errors.New("the screensaver needs an interactive terminal; use `gh art show <name>` to print a single artwork")
	}

	oldState, err := term.MakeRaw(int(os.Stdin.Fd()))
	if err != nil {
		return err
	}
	defer func() { _ = term.Restore(int(os.Stdin.Fd()), oldState) }()

	// The alternate screen keeps the user's scrollback intact on exit.
	fmt.Print(enterAltScreen + hideCursor)
	defer fmt.Print(showCursor + leaveAltScreen)

	// Shuffle artwork order for variety each session
	order := make([]Artwork, len(artworks))
	copy(order, artworks)
	rand.Shuffle(len(order), func(i, j int) {
		order[i], order[j] = order[j], order[i]
	})

	scr := newScreen(os.Stdout)
	scr.clear()
	idx := 0
	width, height := termSize()

	// stopCh cancels the running reveal; doneCh is closed once its goroutine
	// has stopped writing.
	var stopCh, doneCh chan struct{}

	cancelReveal := func() {
		if stopCh == nil {
			return
		}
		if !stopped(stopCh) {
			close(stopCh)
		}
		// Wait so the old reveal cannot draw over the next screen.
		<-doneCh
	}

	show := func(animate bool) {
		cancelReveal()
		f := layout(order[idx], width, height)
		if !animated || !animate {
			scr.draw(f)
			return
		}
		if style != "flip" {
			scr.clear()
		}
		stopCh, doneCh = make(chan struct{}), make(chan struct{})
		go func(stop, done chan struct{}) {
			defer close(done)
			reveal(scr, f, style, stop)
		}(stopCh, doneCh)
	}

	show(true)

	inputCh := make(chan string, 1)
	go readInput(inputCh)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	resizePoll := time.NewTicker(resizePollInterval)
	defer resizePoll.Stop()

	step := func(delta int) {
		idx = (idx + delta + len(order)) % len(order)
		show(true)
		ticker.Reset(interval)
	}

	for {
		select {
		case <-ticker.C:
			step(1)
		case key := <-inputCh:
			switch key {
			case "q", "ctrl-c":
				cancelReveal()
				return nil
			case "n", "tab":
				step(1)
			case "p", "shift-tab":
				step(-1)
			}
		case <-sigCh:
			cancelReveal()
			return nil
		case <-resizePoll.C:
			if w, h := termSize(); w != width || h != height {
				width, height = w, h
				show(false)
			}
		}
	}
}

// revealOnce animates a single artwork on the main screen for `show --reveal`.
func revealOnce(a Artwork, style string) {
	width, height := termSize()
	f := layout(a, width, height)

	stopCh := make(chan struct{})
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)
	go func() {
		if _, ok := <-sigCh; ok {
			close(stopCh)
		}
	}()

	fmt.Print(hideCursor)
	scr := newScreen(os.Stdout)
	scr.clear()
	reveal(scr, f, style, stopCh)
	// Park the cursor under the artwork so the prompt does not land on it.
	fmt.Printf("\033[%d;1H%s\n", f.bottom, showCursor)
}

func readInput(ch chan<- string) {
	reader := bufio.NewReader(os.Stdin)
	for {
		b, err := reader.ReadByte()
		if err != nil {
			return
		}
		switch b {
		case 3: // Ctrl+C
			ch <- "ctrl-c"
		case 9: // Tab
			ch <- "tab"
		case 27: // ESC - start of escape sequence
			// Peek for [ Z (shift-tab)
			next, err := reader.ReadByte()
			if err != nil {
				continue
			}
			if next == '[' {
				code, err := reader.ReadByte()
				if err != nil {
					continue
				}
				if code == 'Z' {
					ch <- "shift-tab"
				}
			}
		default:
			ch <- string(b)
		}
	}
}
