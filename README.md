# Apocrypha

A keyboard-driven terminal web browser. A real (headless) Chromium loads the
page, runs its JavaScript and keeps your cookies. Apocrypha pulls out the
readable content and renders it as Markdown in your terminal.

Built for Arch Linux on Hyprland with kitty or foot, but it should run on any
Linux terminal.

> **Status:** milestone 1 of 8 (core browsing). See [PLAN.md](PLAN.md).

## Install

Requirements: Go 1.25+, and Chromium for the default backend.

```sh
sudo pacman -S go chromium
git clone https://github.com/Peejidle/apocrypha && cd apocrypha
make install          # → ~/.local/bin/apoc
# or: sudo make install PREFIX=/usr/local
```

Make sure `~/.local/bin` is on your `$PATH`.

## Usage

```sh
apoc                              # welcome page; press o to open a URL
apoc https://en.wikipedia.org     # open a page straight away
apoc --lite example.com           # no Chromium, no JavaScript: plain HTTP
```

`--lite` starts instantly and uses almost no memory, but sites that build
their content with JavaScript will come out empty. Lite-mode cookies last
only for the session.

## Keybinds

| Key | Action |
| --- | --- |
| `o` | Open the URL bar (`enter` to go, `esc` to cancel). Scheme is optional. |
| `j` / `k`, `↓` / `↑` | Scroll one line |
| `ctrl-d` / `ctrl-u` | Half page down / up |
| `space` / `ctrl-b` | Page down / up (also `pgdn` / `pgup`, `ctrl-f`) |
| `gg` / `G` | Top / bottom |
| `H` / `L` | Back / forward (scroll position is restored) |
| `r` | Reload |
| `esc` | Stop loading; dismiss a message |
| `q`, `ctrl-c` | Quit |

Top of page is `gg` rather than `g` because `g` is a prefix: `gt` / `gT` will
switch tabs.

## Status bar

```
 NORMAL  https://example.com/page          ⠋ loading  reader  chromium  tab 1/1
 Example Domain
```

From left: input mode, the URL (the target URL while loading), loading
spinner or `ERR`, render mode, backend, tab count. The line below shows the
page title, the URL bar, or the last error. Errors never crash the browser.
They show up here.

## Architecture

```
cmd/apoc            flags, wiring
internal/browser    Backend interface
  ├─ rod.go         headless Chromium via go-rod, persistent profile
  └─ lite.go        net/http + cookie jar (--lite)
internal/render     HTML → Markdown → ANSI (pure, fixture-tested)
internal/ui         Bubble Tea model, status bar, history, keys
testdata/           HTML fixtures and golden Markdown
```

Loading a page:

1. **Backend**: `Navigate` loads the URL. The rod backend waits for the load
   event and then up to 3 s for the DOM to stop changing, so JS-rendered
   pages are captured once they are built. It returns the final URL, title and
   serialized DOM.
2. **Extract**: in reader mode, [go-readability] finds the main content.
   If that fails or finds no text, the whole body is used.
3. **Convert**: [html-to-markdown] (with table and strikethrough plugins)
   turns it into Markdown and makes links absolute.
4. **Render**: [glamour] draws the Markdown for the terminal, wrapped to the
   window width. The Markdown is cached, so a resize only repeats this step.

All of this runs inside a `tea.Cmd`, so the UI never blocks. Each navigation
gets a sequence number, and results that come back for a navigation you have
already left are thrown away. History is kept per tab by the UI rather than by
Chromium, so both backends behave the same, and failed loads never enter the
history.

### Data and privacy

The Chromium profile (cookies, logins, cache) lives in
`~/.local/share/apocrypha/profile` (or `$XDG_DATA_HOME/apocrypha`). Chromium
runs with `--password-store=basic`, so it never waits on a desktop keyring
that may not be running (on a bare Hyprland session it would otherwise hang
on every request). As a result, cookies in that profile are encrypted with
Chromium's built-in key instead of a keyring secret.

The Markdown theme follows your terminal's background (dark or light). Set
`GLAMOUR_STYLE=dark|light|dracula|tokyo-night|…` to override it.

## Development

```sh
make build     # ./bin/apoc
make test      # go vet + go test ./...
make golden    # regenerate testdata/golden after an intended render change
```

Render tests are table-driven over the HTML fixtures in `testdata/`. They check
for required and forbidden content, and also compare against golden Markdown
files. UI tests drive the Bubble Tea model with a fake backend.

## License

MIT. See [LICENSE](LICENSE).

[go-readability]: https://github.com/go-shiori/go-readability
[html-to-markdown]: https://github.com/JohannesKaufmann/html-to-markdown
[glamour]: https://github.com/charmbracelet/glamour
