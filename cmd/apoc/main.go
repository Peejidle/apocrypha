// Command apoc is Apocrypha, a terminal web browser.
//
// Usage:
//
//	apoc [--lite] [URL]
package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"golang.org/x/term"

	"github.com/Peejidle/apocrypha/internal/browser"
	"github.com/Peejidle/apocrypha/internal/media"
	"github.com/Peejidle/apocrypha/internal/render"
	"github.com/Peejidle/apocrypha/internal/ui"
)

// version is overridden at build time by the Makefile via -ldflags.
var version = "dev"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "apoc:", err)
		os.Exit(1)
	}
}

func run() error {
	lite := flag.Bool("lite", false, "use plain HTTP instead of headless Chromium (no JavaScript)")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: apoc [--lite] [URL]\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if *showVersion {
		fmt.Println("apoc", version)
		return nil
	}
	if flag.NArg() > 1 {
		flag.Usage()
		os.Exit(2)
	}
	if !term.IsTerminal(int(os.Stdout.Fd())) {
		return fmt.Errorf("stdout is not a terminal")
	}

	backend, err := newBackend(*lite)
	if err != nil {
		return err
	}
	defer backend.Close()

	model := ui.New(ui.Options{
		Backend:  backend,
		Renderer: render.NewRenderer(glamourStyle()),
		StartURL: flag.Arg(0),
		Graphics: media.Supported(),
	})

	final, err := tea.NewProgram(model, tea.WithAltScreen()).Run()
	if m, ok := final.(ui.Model); ok {
		// Free any images we sent, so the terminal doesn't hold on to them.
		fmt.Print(m.Cleanup())
	}
	return err
}

// newBackend picks the page loader requested on the command line.
func newBackend(lite bool) (browser.Backend, error) {
	if lite {
		return browser.NewLite(), nil
	}
	return browser.NewRod()
}

// glamourStyle chooses the Markdown theme. It must be decided before Bubble
// Tea takes over the terminal, because detecting the background colour means
// querying the terminal and reading its reply. $GLAMOUR_STYLE overrides.
func glamourStyle() string {
	if s := os.Getenv("GLAMOUR_STYLE"); s != "" {
		return s
	}
	if lipgloss.HasDarkBackground() {
		return "dark"
	}
	return "light"
}
