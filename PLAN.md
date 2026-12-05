# Apocrypha — Plan

A terminal web browser in Go. Binary: `apoc`.

```
 keypress ─▶ internal/ui (Bubble Tea model)
                │  tea.Cmd (async)
                ▼
          internal/browser.Backend  ── rod (headless Chromium, JS, cookies)
                │                    └─ lite (net/http, no JS)  [--lite]
                ▼  final DOM (HTML string)
          internal/render
            1. reader extraction (go-readability; fall back to <body>)
            2. HTML → Markdown (html-to-markdown v2)
            3. Markdown → ANSI (glamour, wrapped to the viewport width)
                │
                ▼
          viewport + status bar
```

## Package layout

| Path | Responsibility |
| --- | --- |
| `cmd/apoc/` | Flag parsing (`--lite`, start URL), wiring, program start. Nothing else. |
| `internal/browser/` | `Backend` interface and its two implementations: `rod.go` (headless Chromium with a persistent profile in `~/.local/share/apocrypha/profile`) and `lite.go` (net/http + cookie jar). URL normalisation lives here too. |
| `internal/render/` | Pure functions: HTML → Markdown (reader or full mode) and Markdown → ANSI. No terminal or network access, so it is fully testable against `testdata/` fixtures. |
| `internal/ui/` | Bubble Tea model: URL bar, viewport, status bar, history, key handling. Talks to the backend only through `tea.Cmd`s so the TUI never blocks. |
| `internal/media/` | Kitty graphics protocol (Unicode placeholders), image download and scaling, launching `mpv` / `xdg-open`. |
| `internal/config/` | TOML config (start page, search engine, images, keybinds) and the plain-text bookmarks file. Keybind action names belong to `internal/ui`, which validates them. |
| `testdata/` | Saved HTML fixtures and expectations for the render tests. |

### Key design decisions

- **History is owned by the UI, per tab**, not by Chromium. Back/forward
  re-navigate to the stored URL. This works identically for both backends.
- **Every async result carries a sequence number.** A response for a
  navigation the user has since abandoned is discarded instead of
  clobbering the screen.
- **Errors are messages, not panics.** Backend calls are wrapped with
  `recover`, and every failure ends up in the status bar.
- **Chromium starts lazily** on the first navigation, so the TUI appears
  instantly and `--lite` never touches it.
- **Markdown is cached per page**; resizing the terminal only re-runs
  glamour, not the fetch.
- **`g` is a prefix key.** The spec asks for `g`/`G` top/bottom *and*
  `gt`/`gT` for tabs; those conflict, so top is `gg` (vim-style).
- **Chromium runs with `--password-store=basic`.** Without it a fresh
  profile blocks every network request waiting for a desktop keyring over
  D-Bus. On a keyring-less Hyprland session that answer never arrives.
- **Inline images use kitty's Unicode placeholders.** Each picture is
  transmitted once with a virtual placement and shown by rows of U+10EEEE
  cells. The cells are text, so they scroll, clip and redraw through Bubble
  Tea's line renderer like anything else. The alternative, placing images at
  cursor positions, fights the renderer on every scroll.
- **Config mistakes don't stop startup.** Whatever in the file is valid is
  applied, and the problems are shown in the status bar.

## Milestones

Each milestone is finished, tested and committed before the next starts.

1. **Core browsing** — `o` URL bar, fetch + render, `j/k`, `g/G`,
   `ctrl-d/u`, back/forward `H/L`, reload `r`, quit `q`. Status bar (URL,
   loading state, tab count, mode). Both backends. Render tests with
   fixtures. README, LICENSE, Makefile.
2. **Link hints** — links numbered inline as `[12]`; `f<n>` follows,
   `F<n>` opens in a new tab (new tab lands in M3; until then `F` behaves
   like `f`). Follows as soon as the number is unambiguous, else on enter.
3. **Tabs** — list, `gt`/`gT` switch, `x` close. Each tab has its own
   history and (in rod) its own `*rod.Page`.
4. **Search** — `/` in-page search with `n`/`N`; a bare term in the URL
   bar goes to DuckDuckGo HTML.
5. **Forms** — `i` lists inputs as text fields, fills them through the
   backend, submits. Must handle a basic login.
6. **Media** — `[img: alt]` placeholders; kitty graphics protocol when
   `$TERM` supports it (toggle key); video/YouTube → `mpv`; `O` →
   `xdg-open`.
7. **Reader/full toggle** — `R`.
8. **Config & bookmarks** — `~/.config/apocrypha/config.toml` (keybinds,
   search engine, start page); `b` add bookmark, `B` list.
