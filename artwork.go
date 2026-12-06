package main

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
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

func (a Artwork) lines() []string {
	return strings.Split(strings.Trim(a.Art, "\n"), "\n")
}

func (a Artwork) caption() []string {
	return []string{
		fmt.Sprintf("%s — %s (%s)", a.Artist, a.Title, a.Year),
		a.URL,
	}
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

// loadArtworkDir parses every .txt file in dir. A file that cannot be read or
// parsed is reported in the returned errors rather than dropped silently.
func loadArtworkDir(fsys fs.FS, dir string) ([]Artwork, []error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, []error{err}
	}
	var out []Artwork
	var errs []error
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".txt") {
			continue
		}
		data, err := fs.ReadFile(fsys, filepath.ToSlash(filepath.Join(dir, e.Name())))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		a, err := parseArtworkFile(data)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", e.Name(), err))
			continue
		}
		out = append(out, a)
	}
	return out, errs
}

func loadBuiltinArtworks() ([]Artwork, []error) {
	return loadArtworkDir(embeddedArtworks, "artworks")
}

func loadCustomArtworks() ([]Artwork, []error) {
	dir := customArtworksDir()
	if dir == "" {
		return nil, nil
	}
	return loadArtworkDir(os.DirFS(dir), ".")
}
