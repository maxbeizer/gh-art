package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"
)

func main() {
	builtin, errs := loadBuiltinArtworks()
	custom, customErrs := loadCustomArtworks()
	for _, err := range append(errs, customErrs...) {
		fmt.Fprintln(os.Stderr, "gh-art: skipping artwork:", err)
	}
	artworks := append(builtin, custom...)

	revealStyleHelp := "reveal animation style: " + strings.Join(revealStyles, ", ")

	// revealFlags reads the shared reveal flags; choosing a style implies --reveal.
	revealFlags := func(cmd *cobra.Command) (bool, string, error) {
		animated, _ := cmd.Flags().GetBool("reveal")
		style, _ := cmd.Flags().GetString("reveal-style")
		if cmd.Flags().Changed("reveal-style") {
			animated = true
		}
		return animated, style, validateRevealStyle(style)
	}

	rootCmd := &cobra.Command{
		Use:   "gh-art",
		Short: "Terminal art screensaver for GitHub CLI",
		RunE: func(cmd *cobra.Command, args []string) error {
			interval, _ := cmd.Flags().GetDuration("interval")
			if interval <= 0 {
				return fmt.Errorf("--interval must be greater than zero, got %s", interval)
			}
			animated, style, err := revealFlags(cmd)
			if err != nil {
				return err
			}
			return runScreensaver(artworks, interval, animated, style)
		},
	}

	rootCmd.Flags().Duration("interval", 8*time.Second, "rotation interval (e.g., 10s, 1m)")
	rootCmd.Flags().Bool("reveal", false, "progressively reveal artwork instead of showing it instantly")
	rootCmd.Flags().String("reveal-style", "typewriter", revealStyleHelp)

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
			animated, style, err := revealFlags(cmd)
			if err != nil {
				return err
			}
			for _, a := range artworks {
				if a.Name != args[0] {
					continue
				}
				// A reveal positions the cursor, which only makes sense on a terminal.
				if animated && term.IsTerminal(int(os.Stdout.Fd())) {
					revealOnce(a, style)
				} else {
					width, height := termSize()
					printArtwork(os.Stdout, a, width, height)
				}
				return nil
			}
			return fmt.Errorf("unknown artwork: %s", args[0])
		},
	}

	showCmd.Flags().Bool("reveal", false, "progressively reveal artwork")
	showCmd.Flags().String("reveal-style", "typewriter", revealStyleHelp)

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
			if err := validateImportName(a.Name, builtin); err != nil {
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
