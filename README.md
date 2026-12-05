# Apocrypha

A keyboard-driven terminal web browser for looking things up without
leaving your editor's workspace.

When you're coding you constantly need to check something: a function's
signature, a config option, how a library does X. Switching to your desktop
browser means another workspace, a pile of old tabs, and the YouTube
sidebar waiting to eat twenty minutes. Apocrypha is the other way: open it
in a popup terminal with `apoc pkg slices` or `apoc tokio select`, read the
page, copy the snippet you came for, and quit.

- **Real pages.** A headless Chromium loads the page, runs its JavaScript
  and keeps your cookies, so modern doc sites work.
- **Just the content.** Reader mode pulls out the article and renders it as
  Markdown in your terminal theme's own colours. Code blocks are boxed,
  cookie banners are gone, and there's no sidebar to wander into.
- **Fast to drive.** Numbered link hints, `/` to search the page, `h` to
  jump to a heading, `c` to copy a code block, and search shortcuts like
  `pkg`, `mdn`, `rs` and `arch` that go straight to a site's results.
- **At home in a tiling setup.** Inline images in kitty and Ghostty,
  videos handed to mpv, everything else to your normal browser with `O`.

Built for Arch Linux on Hyprland with Ghostty, kitty or foot, but it should
run on any Linux terminal.

## Install

Requirements: Go 1.26+, and Chromium for the default backend. Optional:
`mpv` and `yt-dlp` to play video, `xdg-utils` for handing links to other
programs, and `wl-clipboard` for copying.

```sh
sudo pacman -S go chromium mpv yt-dlp xdg-utils wl-clipboard
git clone https://github.com/Peejidle/apocrypha && cd apocrypha
make install          # → ~/.local/bin/apoc
# or: sudo make install PREFIX=/usr/local
```

Make sure `~/.local/bin` is on your `$PATH`.

**As an Arch package:** [`packaging/aur/apocrypha-git`](packaging/aur/apocrypha-git)
has a PKGBUILD that builds the latest commit and installs `apoc` to
`/usr/bin`, so pacman can track and remove it:

```sh
cd packaging/aur/apocrypha-git && makepkg -si
```

## Usage

```sh
apoc                              # opens with the URL bar ready: type a URL or a search
apoc go slices sort               # search straight away (DuckDuckGo by default)
apoc pkg.go.dev/slices            # or open a page straight away
apoc --lite example.com           # no Chromium, no JavaScript: plain HTTP
apoc --config ~/alt.toml          # a different config file
apoc --dump-theme terminal > my.json  # a theme to start customizing from
```

Everything after the flags is joined into one URL or search, just as if you
had typed it into the URL bar (`o`), so put the flags first. Quotes aren't
needed: `apoc go slices sort` searches for "go slices sort". If a
`start_page` is set in the [config](#configuration), plain `apoc` opens that
instead of the URL bar. `esc` leaves the URL bar for the welcome page and its
list of keys.

`--lite` starts instantly and uses almost no memory, but sites that build
their content with JavaScript will come out empty. Lite-mode cookies last
only for the session.

### A quick-reference popup

Apocrypha suits quick lookups while you code. Pop it up over your editor,
search, read, press `q`, and you're back. No tabs pile up and there's no
feed to wander into. On Hyprland (Lua config), open it in a floating
terminal window with a keybind:

```lua
-- binds.lua
hl.bind(mainMod .. " + ALT + W", hl.dsp.exec_cmd("ghostty --class=apoc.popup -e apoc"))

-- rules.lua
hl.window_rule({
    name = "apoc-float",
    match = { class = "^(apoc\\.popup)$" },
    float = true,
    center = true,
    size = "1300 900",
})
```

The `--class` flag gives the window its own class, so the rule only applies
to this terminal and not your other Ghostty windows. kitty's equivalent is
`kitty --class apoc.popup apoc`, and foot's is `foot --app-id apoc.popup apoc`.
Make the window about 100 columns wide, since that's where text wraps by
default (`max_width`).

## Keybinds

| Key | Action |
| --- | --- |
| `o` | Open the URL bar (`enter` to go, `esc` to cancel). Scheme is optional; plain words search the web. |
| `t` | Open the URL bar for a new tab |
| `f` *N* | Follow link *N* (see [Link hints](#link-hints)) |
| `F` *N* | Follow link *N* in a new tab |
| `j` / `k`, `↓` / `↑` | Scroll one line |
| `ctrl-d` / `ctrl-u` | Half page down / up |
| `space` / `ctrl-b` | Page down / up (also `pgdn` / `pgup`, `ctrl-f`) |
| `gg` / `G` | Top / bottom |
| `/` | Search the page as you type (`enter` keep, `esc` cancel) |
| `n` / `N` | Next / previous match (wraps); `esc` clears the highlight |
| `H` / `L` | Back / forward (scroll position is restored) |
| `gt` / `gT` | Next / previous tab (wraps around) |
| `T` | Tab list: `j`/`k` move, `enter` switch, `x` close, `1`–`9` jump, `esc` back |
| `x` | Close tab (closing the last one leaves a blank tab, not a quit) |
| `i` | Fill in a form (see [Forms](#forms)) |
| `R` | Reader mode ⇄ full page (see [Reader mode](#reader-mode)) |
| `I` | Inline images on / off (see [Images and video](#images-and-video)) |
| `O` | Open the current page in your desktop web browser (`xdg-open`) |
| `h` | List the page's headings; enter jumps to one |
| `c` | Copy a code block (see [Copying](#copying)) |
| `y` | Copy the current page's address |
| `b` | Bookmark the current page |
| `B` | Bookmarks: `j`/`k` move, `enter` open, `t` open in new tab, `x` delete, `esc` back |
| `r` | Reload |
| `esc` | Stop loading; dismiss a message |
| `q`, `ctrl-c` | Quit |
| `?` | Show every keybind in a popup (any key closes it). Works everywhere except while typing. |

All of these except the `g` sequences can be rebound in the
[config file](#configuration).

Top of page is `gg` rather than `g` because `g` is a prefix, also used by
`gt` / `gT`.

## Search

**The web:** type words in the URL bar. Input is treated as an address
when it has a scheme, or is a single word that looks like a host (`go.dev`,
`localhost:3000`, an IP). Everything else (`golang`, `rust borrow checker`,
`3.14`) goes to DuckDuckGo's JavaScript-free results page. Result links
point straight at their destination, not at DuckDuckGo's redirect.

**Pages you've visited:** the URL bar completes addresses from your
bookmarks and history as you type, with the rest shown greyed out (type
`go.dev/d` and it offers `go.dev/doc/effective_go`). `tab` accepts the
completion, `↑`/`↓` pick another, and enter opens what you actually typed.
Search result pages aren't offered.

**The page:** `/` searches what is on screen as you type, highlights every
match and jumps to the first one below where you are. Lowercase queries
ignore case, while a capital letter makes the match exact (vim's
smartcase). A match that a line wrap splits in two is not found. The search
clears when you navigate or switch tabs.

## Forms

`i` collects the page's forms. If there is more than one, pick one with
`j`/`k` and `enter` (or its number). The form then opens in an editor:

```
  login  POST https://example.com/session

  ▸ Username              alice
    Password              •••••••
    Remember me           [x]
    Section               ‹ Guides ›
                           Sign in    Sign in with SSO
```

`tab`/`↓` and `shift-tab`/`↑` move between fields. Text fields are ordinary
text inputs, and passwords are masked. `space` ticks checkboxes and picks
radio buttons, and `←`/`→` cycle a dropdown. `enter` submits from any field,
as the first button would. On a button row, `enter` submits with that
button. `esc` cancels.

Hidden fields (such as CSRF tokens) are sent but not shown. File uploads
aren't supported. The result loads as a new history entry.

- **Chromium** fills the real page. It types into text fields, so pages
  that watch keystrokes see genuine input, then clicks the chosen button or
  submits the form. Fields that sit outside a `<form>`, as on many
  script-driven login pages, are submitted by pressing Enter in the last
  one. If the page handles the submit in script without navigating, the
  updated page is captured once it settles.
- **Lite** builds the request a browser would send (GET, urlencoded or
  multipart POST) and keeps any cookie it sets for the session. Script-only
  forms can't work without JavaScript.

## Tabs

New tabs (`t`, `F`) open right after the current one and take focus. Once
there is more than one tab, a tab bar appears at the top. Each tab has its
own history and scroll position, and on the Chromium backend its own page
target. Cookies are shared across tabs. Tabs keep loading in the background
while you are elsewhere, and a background failure is reported as
`tab 3: …`.

## Link hints

Every link is numbered inline, right after its text: `the Weser[3] estuary`.
Link URLs are never printed in the page text. The number is how you follow
a link.

Press `f` and type the number. The bottom line previews where it goes as you
type. Apocrypha follows the link as soon as the number is unambiguous: on a
page with 40 links, `f7` goes straight to link 7, while `f3` waits because
30–39 exist. Press `enter` to go to `3` itself. `backspace` edits and `esc`
cancels.

A URL that appears several times on a page keeps a single number. Footnote
links like Wikipedia's `[12]` show only the hint, so you don't get `[12][57]`.
`javascript:` and bare `#` links aren't numbered. They render as plain text.
Following a `mailto:` or other non-web link hands it to `xdg-open`, and a
video link plays in mpv (see below).

## Search shortcuts

Start a search with a shortcut word to search one site directly:

| Type | Searches |
| --- | --- |
| `pkg slices` | Go packages (pkg.go.dev) |
| `mdn fetch` | MDN web docs |
| `rs serde` | Rust crates (docs.rs) |
| `py pathlib` | Python docs |
| `arch hyprland` | Arch wiki |
| `wiki lighthouse` | Wikipedia |
| `gh bubbletea` | GitHub repositories |
| `so go generics` | Stack Overflow |

They work in the URL bar and on the command line (`apoc pkg slices`). MDN
and Stack Overflow go through DuckDuckGo, restricted to the site: their own
search pages build results in script (MDN) or show headless browsers a
captcha (Stack Overflow). Add your own, or change or remove these, under
`[shortcuts]` in the [config](#configuration):

```toml
[shortcuts]
godoc = "https://go.dev/search?q=%s"   # %s is where your words go
home  = "https://github.com/me"        # no %s: an alias, typed on its own
so    = ""                             # remove a built-in
```

## Headings

`h` lists the page's headings as an outline, with the cursor on the section
you're reading. Move with `j`/`k` and press enter to jump there: handy for
going straight to one part of a long doc page.

## Copying

`c` copies a code block to the clipboard. If only one code box is on screen,
it's copied straight away. Otherwise each box shows a number on its top
border (`╭─[2]───`); type it, as with link hints. You get the code exactly as
the page has it, with no box borders, padding or changed indentation. A
snippet the page splits into pieces (drawn in one box) is copied whole. `y`
copies the page's address.

The clipboard is set with `wl-copy` (Wayland, from `wl-clipboard`), or with
`xclip` or `xsel` (X11). If none of those is installed, apoc asks the
terminal to do it (the OSC 52 escape sequence), which Ghostty, kitty and foot
support.

## Reader mode

Pages open in **reader mode**: [go-readability] picks out the article and
drops navigation, sidebars and footers. `R` switches to the **full page** and
back. The setting applies to every tab. The page is converted again from the
copy already loaded, so nothing is re-fetched, and you land at the top.

Some pages have no article to extract, like search results, front pages and
link lists. Reader mode then shows the page's main area (its `<main>`
element), skipping the site's navigation, and the status bar says
`reader: main area`. If the page doesn't mark a main area, you get the whole
page, and the status bar says `reader: full page`.

In both modes, cookie and consent banners are removed: elements whose id
or class names a banner (cookie, consent, gdpr, OneTrust, Cookiebot and
other consent platforms) and whose short text reads like one. Their
"accept" and "reject" buttons wouldn't do anything here anyway.

## Images and video

Images show as `[img: alt text]` (or `[img]` without alt text). An image
inside a link keeps its hint, so `f` still follows it.

In **kitty** and **Ghostty**, the pictures themselves are drawn inline with the
[kitty graphics protocol]. Apocrypha uses the protocol's Unicode placeholders,
so the pictures scroll with the text like ordinary characters. Only images that
stand on their own (a photo or figure, not an icon in a sentence) are drawn,
up to 12 per page and 60×20 cells each. The `[img: …]` line stays below each
picture as its caption. `I` toggles the pictures. Images are on by default
when the terminal supports them: `$TERM=xterm-kitty`, `$KITTY_WINDOW_ID`, or
Ghostty. foot doesn't support the protocol, and inside tmux or screen it is
turned off, so there you get the text placeholders.

Videos are handed to **mpv**, which plays YouTube and Vimeo through yt-dlp.
This happens when you follow (`f`/`F`) or type a video URL: YouTube watch,
shorts and youtu.be links, Vimeo, and direct links to video or audio files and
`.m3u8` streams. Embedded players (`<video>`, `<audio>`, YouTube and Vimeo
iframes) show up as `[video: …]` links you can follow. mpv opens in its own
window, detached from the terminal.

[kitty graphics protocol]: https://sw.kovidgoyal.net/kitty/graphics-protocol/

## Mouse

Apocrypha is keyboard-driven, but `mouse = true` in the config turns on
wheel scrolling: three lines a step on a page, or one row at a time in the
tab, bookmark and heading lists. It's off by default because while a program
has the mouse, selecting text in the terminal takes shift + drag.

## Configuration

Settings live in `~/.config/apocrypha/config.toml` (or
`$XDG_CONFIG_HOME/apocrypha/config.toml`). Everything is optional.
[`config.example.toml`](config.example.toml) lists every setting and every
bindable action with its default keys. Copy it to get started:

```sh
mkdir -p ~/.config/apocrypha
cp config.example.toml ~/.config/apocrypha/config.toml
```

```toml
start_page    = "https://lobste.rs"   # opened when no URL is given
search_engine = "brave"               # or a URL with %s for the query
images        = false                 # start with inline images off
history       = false                 # don't keep a history
mouse         = true                  # scroll with the mouse wheel

[style]
max_width = 100                       # longest line; wider windows centre the text
theme     = "terminal"                # built-in name or a JSON theme file
links     = "subtle"                  # badge, subtle, or hidden

[keys]
quit      = "Q"                       # a key…
down      = ["j", "ctrl+n"]           # …or a list (replaces the defaults)
page_down = ["space", "ctrl+f"]
```

Search engines by name: `duckduckgo` (the default, its HTML version),
`google`, `bing`, `brave`, `startpage`, `kagi`, `mojeek`, `wikipedia`.

### Styling

- **`max_width`** caps the line length (100 columns by default) and centres
  the text in wider windows. Long lines are hard to read, and in a big
  terminal they can stretch to 200+ characters. Set it to `0` to use the
  whole window.
- **`theme`** picks the colours. The default, `terminal`, uses only your
  terminal's 16 palette colours, for text and for code highlighting. It
  matches whatever colour scheme your terminal has (a Ghostty or kitty
  theme, say) and follows it when you switch. Other built-in themes, `dark`,
  `light`, `dracula`, `tokyo-night`, `pink`, `ascii` and `notty`, use fixed
  colours. Or write your own JSON theme file. To make one, dump a built-in
  theme and edit it:

  ```sh
  apoc --dump-theme terminal > ~/.config/apocrypha/theme.json
  ```

  then set `theme = "~/.config/apocrypha/theme.json"`. The format is
  [glamour's style format]: colours (256-colour numbers like `"203"`, or
  `"#rrggbb"`), bold, italic and so on for each element (`document`,
  `heading`, `h1`–`h6`, `paragraph`, `link`, `code`, `code_block`, `table`,
  …). Use colour numbers `"0"`–`"15"` to stay on your terminal's palette.
  Link-number badges use the theme's `code` colours. If every code
  highlighting colour (`code_block.chroma`) is one of chroma's 16 palette
  values, as in the `terminal` theme, code is highlighted with palette
  colours too. The
  `GLAMOUR_STYLE` environment variable overrides the theme for one run.
- **`links`** sets how link numbers look: `badge` (coloured `[12]`, the
  default), `subtle` (dim `[12]`), or `hidden`. Hidden numbers appear only
  while you pick a link with `f` / `F`. The text doesn't shift when they do,
  because room for them is kept, so lines can wrap a little early.

- **Code blocks** (`<pre>` on the page) are drawn in a box, so they stand
  apart from the prose. Preformatted text inside tables and lists isn't
  boxed.

[glamour's style format]: https://github.com/charmbracelet/glamour/tree/master/styles

Problems in the file are shown in the status bar at startup, such as an
unknown setting, an unknown action, or two actions sharing a key. The rest
of the file still applies, so a typo never stops the browser from starting.

## Bookmarks

`b` bookmarks the current page and `B` lists your bookmarks. They are kept in
`~/.local/share/apocrypha/bookmarks` as plain text: one per line, the URL,
then a space, then the title. Edit it by hand if you like. apoc rewrites the
file when you add or delete a bookmark, so comments you add will be lost.

## Status bar

```
 NORMAL  https://example.com/page          ⠋ loading  reader  chromium  tab 1/1
 Example Domain
```

From left: input mode, the URL (the target URL while loading), loading
spinner or `ERR`, render mode (`reader`, `full`, or `reader: main area` / `reader: full page`
when there was no article to extract), backend, tab count. The line below shows the
page title, the URL bar, or the last error. Errors never crash the browser.
They show up here.

## Architecture

```
cmd/apoc            flags, wiring
internal/browser    Backend (factory) and Session (one per tab) interfaces,
                    URL-bar input → URL (search shortcuts)
  ├─ rod.go         headless Chromium via go-rod, persistent profile
  └─ lite.go        net/http + cookie jar (--lite)
internal/render     HTML → Markdown → ANSI (pure, fixture-tested)
internal/media      kitty graphics, image download, mpv / xdg-open
internal/config     config.toml, bookmarks and history files
internal/clip       clipboard (wl-copy, xclip, xsel, OSC 52)
internal/ui         Bubble Tea model: nav, tabs, hints, status bar, keys
testdata/           HTML fixtures and golden Markdown
```

Loading a page:

1. **Backend**: `Navigate` loads the URL. The rod backend waits for the load
   event and then up to 3 s for the DOM to stop changing, so JS-rendered
   pages are captured once they are built. It returns the final URL, title and
   serialized DOM.
2. **Extract**: cookie and consent banners are removed first. In reader
   mode, [go-readability] then finds the main content. If that fails, finds
   no text, or keeps under 40% of the page's words, the page's `<main>` is
   used, or failing that the whole body. Articles keep 80–95%, while front pages and
   search results, where readability latches onto one box, keep far less.
   Dropdowns (`<select>`) are removed, because their options aren't content.
   Images become `[img: alt]`, and media players become `[video: …]` links.
3. **Number links**: each `<a href>` is unwrapped, followed by an `[N]`
   marker, and its absolute URL is recorded in `Document.Links`. The
   brackets are private-use characters, so after rendering they can be styled
   as a badge, dimmed, or hidden without re-wrapping the text. Code blocks
   and headings are tagged the same way, so the renderer can box the code
   and the UI can number the boxes (`c`) and list the headings (`h`).
4. **Convert**: [html-to-markdown] (with table and strikethrough plugins)
   turns it into Markdown.
5. **Render**: [glamour] draws the Markdown for the terminal, wrapped to the
   window width (or `max_width`, centred). The Markdown is cached, so a resize only repeats this step.

With images on, standalone images are then downloaded in the background,
scaled down, sent to the terminal once each, and swapped in for marker lines
left in the Markdown.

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

Chromium allows only one browser per profile. If you start a second `apoc`
while one is already running, the second uses a temporary profile, deleted
when it exits, and the status bar shows `chromium (temp profile)`. It works
normally, but without your saved cookies and logins.

Visited pages are listed in `~/.local/share/apocrypha/history` (the last
2,000, most recent first), for URL-bar completion. Delete the file to clear
it, or set `history = false` to stop keeping one.

By default the colours come from your terminal's own palette, so they match
its colour scheme. See [Styling](#styling) to change them.

## Development

```sh
make build     # ./bin/apoc
make test      # go vet + go test ./... (starts headless Chromium for some tests)
make test-short  # skip the Chromium tests (what CI runs)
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
