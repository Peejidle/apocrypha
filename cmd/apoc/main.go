// Command apoc is Apocrypha, a terminal web browser.
//
// Usage:
//
//	apoc [--lite] [--config FILE] [URL | search words...]
//
// Settings are read from ~/.config/apocrypha/config.toml; see
// config.example.toml in the source tree.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/term"

	"github.com/Peejidle/apocrypha/internal/browser"
	"github.com/Peejidle/apocrypha/internal/config"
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
	configPath := flag.String("config", "", "config file (default ~/.config/apocrypha/config.toml)")
	dumpTheme := flag.String("dump-theme", "", "print a built-in theme as JSON (a starting point for a custom theme) and exit")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: apoc [--lite] [--config FILE] [URL | search words...]\n\nFlags go before the URL or words.\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if *showVersion {
		fmt.Println("apoc", version)
		return nil
	}
	if *dumpTheme != "" {
		data, err := render.ThemeJSON(*dumpTheme)
		if err != nil {
			return err
		}
		fmt.Println(string(data))
		return nil
	}
	if !term.IsTerminal(int(os.Stdout.Fd())) {
		return fmt.Errorf("stdout is not a terminal")
	}

	// Config problems are shown in the status bar rather than refusing to
	// start: a typo shouldn't lock you out of your browser.
	var warnings []error
	cfg, err := loadConfig(*configPath)
	if err != nil {
		warnings = append(warnings, err)
	}
	bookmarks, err := loadBookmarks()
	if err != nil {
		warnings = append(warnings, err)
	}
	var history *config.History
	if cfg.History == nil || *cfg.History {
		if history, err = loadHistory(); err != nil {
			warnings = append(warnings, err)
		}
	}
	shortcuts, err := browser.MergeShortcuts(cfg.Shortcuts)
	if err != nil {
		warnings = append(warnings, err)
	}
	renderer, err := newRenderer(cfg.Style)
	if err != nil {
		warnings = append(warnings, err)
	}

	backend, err := newBackend(*lite)
	if err != nil {
		return err
	}
	defer backend.Close()

	// Everything after the flags is one URL or a search: apoc go slices sort
	start := strings.Join(flag.Args(), " ")
	if start == "" {
		start = cfg.StartPage
	}
	keys := map[string][]string{}
	for action, k := range cfg.Keys {
		keys[action] = k
	}
	model := ui.New(ui.Options{
		Backend:  backend,
		Renderer: renderer,
		StartURL: start,
		// Nothing to open: start in the URL bar, ready to type.
		PromptOnStart: start == "",
		SearchURL:     cfg.SearchEngine,
		Shortcuts:     shortcuts,
		Keys:          keys,
		Bookmarks:     bookmarks,
		History:       history,
		Warning:       errors.Join(warnings...),
		Graphics:      media.Supported(),
		NoImages:      cfg.Images != nil && !*cfg.Images,
	})

	progOpts := []tea.ProgramOption{tea.WithAltScreen()}
	if cfg.Mouse {
		progOpts = append(progOpts, tea.WithMouseCellMotion())
	}
	final, err := tea.NewProgram(model, progOpts...).Run()
	if m, ok := final.(ui.Model); ok {
		// Free any images we sent, so the terminal doesn't hold on to them.
		fmt.Print(m.Cleanup())
	}
	return err
}

// loadConfig reads the config file: path, or the default location.
func loadConfig(path string) (config.Config, error) {
	if path == "" {
		var err error
		if path, err = config.Path(); err != nil {
			return config.Config{}, err
		}
	} else if _, err := os.Stat(path); err != nil {
		return config.Config{}, err // an explicit file must exist
	}
	return config.Load(path)
}

// loadBookmarks opens the bookmarks file in the data directory.
func loadBookmarks() (*config.Bookmarks, error) {
	dir, err := browser.DataDir()
	if err != nil {
		return nil, err
	}
	return config.LoadBookmarks(config.BookmarksPath(dir))
}

// loadHistory opens the history file in the data directory.
func loadHistory() (*config.History, error) {
	dir, err := browser.DataDir()
	if err != nil {
		return nil, err
	}
	return config.LoadHistory(config.HistoryPath(dir))
}

// newBackend picks the page loader requested on the command line.
func newBackend(lite bool) (browser.Backend, error) {
	if lite {
		return browser.NewLite(), nil
	}
	return browser.NewRod()
}

// newRenderer builds the page renderer from the [style] settings. On a bad
// setting it reports the problem and uses the default for that setting.
func newRenderer(cs config.Style) (*render.Renderer, error) {
	var problems []error
	st := render.Style{Theme: glamourStyle(cs.Theme), MaxWidth: cs.TextWidth()}
	if cs.Links != "" {
		links, err := render.ParseLinkStyle(cs.Links)
		if err != nil {
			problems = append(problems, err)
		}
		st.Links = links
	}
	r, err := render.New(st)
	if err != nil {
		problems = append(problems, err)
		st.Theme = glamourStyle("auto")
		r, err = render.New(st)
		if err != nil {
			return nil, err // can't happen: built-in themes always load
		}
	}
	return r, errors.Join(problems...)
}

// glamourStyle chooses the Markdown theme: $GLAMOUR_STYLE for one run,
// else the config file's theme, else "terminal", which uses the terminal's
// own palette and so suits any colour scheme, dark or light.
func glamourStyle(configured string) string {
	if s := os.Getenv("GLAMOUR_STYLE"); s != "" {
		return s
	}
	if configured != "" && configured != "auto" {
		return configured
	}
	return "terminal"
}
