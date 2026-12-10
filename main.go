package main

import (
	"bufio"
	"embed"
	"fmt"
	"io/fs"
	"math/rand"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"
)

type Artwork struct {
	Name   string
	Title  string
	Artist string
	Year   string
	URL    string
	Art    string
}

//go:embed artworks/*.txt
var embeddedArtworks embed.FS

var artworks []Artwork

func init() {
	artworks = loadEmbeddedArtworks()
	artworks = append(artworks, loadCustomArtworks()...)
}

func customArtworksDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "gh-art", "artworks")
}

func parseArtworkFile(data []byte) (Artwork, error) {
	content := string(data)
	if !strings.HasPrefix(content, "---\n") {
		return Artwork{}, fmt.Errorf("missing frontmatter")
	}
	rest := content[4:]
	idx := strings.Index(rest, "\n---\n")
	if idx < 0 {
		return Artwork{}, fmt.Errorf("missing closing frontmatter delimiter")
	}
	header := rest[:idx]
	art := rest[idx+5:]

	a := Artwork{Art: strings.Trim(art, "\n")}
	for _, line := range strings.Split(header, "\n") {
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		val = strings.TrimSpace(val)
		switch strings.TrimSpace(key) {
		case "name":
			a.Name = val
		case "title":
			a.Title = val
		case "artist":
			a.Artist = val
		case "year":
			a.Year = val
		case "url":
			a.URL = val
		}
	}
	if a.Name == "" {
		return Artwork{}, fmt.Errorf("artwork missing required 'name' field")
	}
	return a, nil
}

var artworkNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

// validateImportName rejects names that are unsafe as a filename or that
// collide with a built-in artwork, which `show` would always resolve first.
func validateImportName(name string, builtin []Artwork) error {
	if !artworkNamePattern.MatchString(name) {
		return fmt.Errorf("name %q may only contain letters, digits, '-' and '_'", name)
	}
	for _, a := range builtin {
		if a.Name == name {
			return fmt.Errorf("name %q is already used by a built-in artwork", name)
		}
	}
	return nil
}

func loadEmbeddedArtworks() []Artwork {
	var out []Artwork
	entries, err := fs.ReadDir(embeddedArtworks, "artworks")
	if err != nil {
		return nil
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".txt") {
			continue
		}
		data, err := fs.ReadFile(embeddedArtworks, "artworks/"+e.Name())
		if err != nil {
			continue
		}
		a, err := parseArtworkFile(data)
		if err != nil {
			continue
		}
		out = append(out, a)
	}
	return out
}

func loadCustomArtworks() []Artwork {
	dir := customArtworksDir()
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []Artwork
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".txt") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		a, err := parseArtworkFile(data)
		if err != nil {
			continue
		}
		out = append(out, a)
	}
	return out
}

func main() {
	rootCmd := &cobra.Command{
		Use:   "gh-art",
		Short: "Terminal art screensaver for GitHub CLI",
		RunE: func(cmd *cobra.Command, args []string) error {
			interval, _ := cmd.Flags().GetDuration("interval")
			reveal, _ := cmd.Flags().GetBool("reveal")
			revealStyle, _ := cmd.Flags().GetString("reveal-style")
			if cmd.Flags().Changed("reveal-style") {
				reveal = true
			}
			if interval <= 0 {
				return fmt.Errorf("--interval must be greater than zero, got %s", interval)
			}
			return runScreensaver(interval, reveal, revealStyle)
		},
	}

	rootCmd.Flags().Duration("interval", 8*time.Second, "rotation interval (e.g., 10s, 1m)")
	rootCmd.Flags().Bool("reveal", false, "progressively reveal artwork instead of showing it instantly")
	rootCmd.Flags().String("reveal-style", "typewriter", "reveal animation style: typewriter, random, fade, flip")

	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List available artworks",
		Run: func(cmd *cobra.Command, args []string) {
			for _, a := range artworks {
				fmt.Printf("%-15s  %s — %s (%s)\n", a.Name, a.Artist, a.Title, a.Year)
				fmt.Printf("%-15s  %s\n", "", a.URL)
			}
		},
	}

	showCmd := &cobra.Command{
		Use:   "show <name>",
		Short: "Show a specific artwork",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			reveal, _ := cmd.Flags().GetBool("reveal")
			revealStyle, _ := cmd.Flags().GetString("reveal-style")
			if cmd.Flags().Changed("reveal-style") {
				reveal = true
			}
			for _, a := range artworks {
				if a.Name == name {
					if reveal {
						width, height, err := term.GetSize(int(os.Stdout.Fd()))
						if err != nil || width == 0 || height == 0 {
							width, height = 80, 24
						}
						stopCh := make(chan struct{})
						revealArtwork(a, revealStyle, width, height, stopCh, nil)
					} else {
						drawArtwork(a)
					}
					return nil
				}
			}
			return fmt.Errorf("unknown artwork: %s", name)
		},
	}

	showCmd.Flags().Bool("reveal", false, "progressively reveal artwork")
	showCmd.Flags().String("reveal-style", "typewriter", "reveal animation style: typewriter, random, fade, flip")

	importCmd := &cobra.Command{
		Use:   "import <file>",
		Short: "Import a custom artwork file",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			data, err := os.ReadFile(args[0])
			if err != nil {
				return err
			}
			a, err := parseArtworkFile(data)
			if err != nil {
				return fmt.Errorf("invalid artwork file: %w", err)
			}
			if err := validateImportName(a.Name, loadEmbeddedArtworks()); err != nil {
				return fmt.Errorf("invalid artwork file: %w", err)
			}
			dir := customArtworksDir()
			if dir == "" {
				return fmt.Errorf("could not determine home directory")
			}
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
			dest := filepath.Join(dir, a.Name+".txt")
			if err := os.WriteFile(dest, data, 0o644); err != nil {
				return err
			}
			fmt.Printf("Imported %q to %s\n", a.Name, dest)
			return nil
		},
	}

	rootCmd.AddCommand(listCmd, showCmd, importCmd)

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func runScreensaver(interval time.Duration, reveal bool, revealStyle string) error {
	oldState, err := term.MakeRaw(int(os.Stdin.Fd()))
	if err != nil {
		return err
	}
	defer func() { _ = term.Restore(int(os.Stdin.Fd()), oldState) }()

	// Hide cursor
	fmt.Print("\033[?25l")
	defer fmt.Print("\033[?25h")

	// Shuffle artwork order for variety each session
	order := make([]Artwork, len(artworks))
	copy(order, artworks)
	rand.Shuffle(len(order), func(i, j int) {
		order[i], order[j] = order[j], order[i]
	})

	clearScreen()
	idx := 0
	var prevArt *Artwork // tracks previous artwork for flip transitions

	// stopCh controls the current reveal animation; closing it cancels the reveal
	// doneCh is closed when that reveal's goroutine has stopped writing.
	var stopCh, doneCh chan struct{}

	showArtwork := func() {
		if reveal {
			width, height, err := term.GetSize(int(os.Stdout.Fd()))
			if err != nil || width == 0 || height == 0 {
				width, height = 80, 24
			}
			stopCh = make(chan struct{})
			doneCh = make(chan struct{})
			go func(a Artwork, style string, w, h int, ch, done chan struct{}, prev *Artwork) {
				defer close(done)
				revealArtwork(a, style, w, h, ch, prev)
			}(order[idx], revealStyle, width, height, stopCh, doneCh, prevArt)
		} else {
			drawArtwork(order[idx])
		}
	}

	cancelReveal := func() {
		if stopCh != nil {
			select {
			case <-stopCh:
				// already closed
			default:
				close(stopCh)
			}
			// Wait so the old reveal cannot draw over the next screen.
			<-doneCh
		}
	}

	showArtwork()

	inputCh := make(chan string, 1)
	go readInput(inputCh)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	isFlip := reveal && revealStyle == "flip"

	for {
		select {
		case <-ticker.C:
			cancelReveal()
			prevArt = &order[idx]
			idx = (idx + 1) % len(order)
			if !isFlip {
				clearScreen()
			}
			showArtwork()
			ticker.Reset(interval)
		case key := <-inputCh:
			switch key {
			case "q", "ctrl-c":
				cancelReveal()
				clearScreen()
				return nil
			case "n", "tab":
				cancelReveal()
				prevArt = &order[idx]
				idx = (idx + 1) % len(order)
				if !isFlip {
					clearScreen()
				}
				showArtwork()
				ticker.Reset(interval)
			case "p", "shift-tab":
				cancelReveal()
				prevArt = &order[idx]
				idx = (idx - 1 + len(order)) % len(order)
				if !isFlip {
					clearScreen()
				}
				showArtwork()
				ticker.Reset(interval)
			}
		case <-sigCh:
			cancelReveal()
			clearScreen()
			return nil
		}
	}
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

func drawArtwork(a Artwork) {
	width, height, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || width == 0 || height == 0 {
		width, height = 80, 24
	}

	f := layout(a, width, height)
	fmt.Print(strings.Repeat("\r\n", f.top))
	for _, row := range f.rows() {
		fmt.Printf("%s\r\n", row)
	}
}

func clearScreen() {
	fmt.Print("\033[2J\033[H")
}

// revealArtwork progressively renders an artwork using the given style.
// It stops early if stopCh is closed. prevArt is used by the "flip" style
// to transition from the previous artwork (Vanna White tile-flip effect).
func revealArtwork(a Artwork, style string, width, height int, stopCh <-chan struct{}, prevArt *Artwork) {
	play(os.Stdout, revealSteps(a, prevArt, style, width, height), stopCh)
}
