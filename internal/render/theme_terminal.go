package render

import (
	"encoding/json"

	"github.com/charmbracelet/glamour/ansi"
)

// The "terminal" theme uses only the terminal's 16 palette colours, so it
// matches whatever colour scheme the terminal is set to (a Ghostty or kitty
// theme, say) on dark and light backgrounds alike.
//
// Text elements use palette numbers ("1"–"15"). Code highlighting goes
// through chroma, which takes RGB colours; the values below are exactly the
// keys of chroma's 16-colour table, and themes whose highlighting uses only
// those are rendered with its "terminal16" formatter (see usesPalette), which
// emits palette codes rather than fixed RGB.
const terminalThemeJSON = `{
  "document": {"block_prefix": "\n", "block_suffix": "\n", "margin": 2},
  "block_quote": {"indent": 1, "indent_token": "│ ", "color": "8", "italic": true},
  "paragraph": {},
  "list": {"level_indent": 2},
  "heading": {"block_suffix": "\n", "color": "4", "bold": true},
  "h1": {"color": "5", "bold": true, "underline": true},
  "h2": {"color": "4"},
  "h3": {"color": "6"},
  "h4": {"color": "6"},
  "h5": {"color": "6", "bold": false},
  "h6": {"color": "8", "bold": false},
  "text": {},
  "strikethrough": {"crossed_out": true},
  "emph": {"italic": true},
  "strong": {"bold": true},
  "hr": {"color": "8", "format": "\n────────\n"},
  "item": {"block_prefix": "• "},
  "enumeration": {"block_prefix": ". "},
  "task": {"ticked": "[✓] ", "unticked": "[ ] "},
  "link": {"color": "4", "underline": true},
  "link_text": {"color": "6"},
  "image": {"color": "5", "underline": true},
  "image_text": {"color": "8"},
  "code": {"color": "3"},
  "code_block": {
    "margin": 2,
    "chroma": {
      "error": {"color": "#7f0000"},
      "comment": {"color": "#555555", "italic": true},
      "comment_preproc": {"color": "#7f007f"},
      "keyword": {"color": "#7f007f"},
      "keyword_reserved": {"color": "#7f007f"},
      "keyword_namespace": {"color": "#7f007f"},
      "keyword_type": {"color": "#007f7f"},
      "name_builtin": {"color": "#007f7f"},
      "name_tag": {"color": "#00007f"},
      "name_attribute": {"color": "#7f7fe0"},
      "name_class": {"color": "#7f7fe0", "bold": true},
      "name_constant": {"color": "#7f7fe0"},
      "name_decorator": {"color": "#7f7fe0"},
      "name_exception": {"color": "#7f0000"},
      "name_function": {"color": "#00007f"},
      "literal": {"color": "#7f7fe0"},
      "literal_number": {"color": "#7f7fe0"},
      "literal_date": {"color": "#7f7fe0"},
      "literal_string": {"color": "#007f00"},
      "literal_string_escape": {"color": "#007f7f"},
      "generic_deleted": {"color": "#7f0000"},
      "generic_emph": {"italic": true},
      "generic_inserted": {"color": "#007f00"},
      "generic_strong": {"bold": true},
      "generic_subheading": {"color": "#555555"}
    }
  },
  "table": {},
  "definition_list": {},
  "definition_term": {"bold": true},
  "definition_description": {"block_prefix": "\n  "},
  "html_block": {},
  "html_span": {}
}`

// terminalTheme parses terminalThemeJSON.
func terminalTheme() ansi.StyleConfig {
	var cfg ansi.StyleConfig
	if err := json.Unmarshal([]byte(terminalThemeJSON), &cfg); err != nil {
		panic("terminal theme: " + err.Error()) // a bug: covered by tests
	}
	return cfg
}

// chroma16 are the colours of chroma's 16-colour table.
var chroma16 = map[string]bool{
	"#000000": true, "#7f0000": true, "#007f00": true, "#7f7fe0": true,
	"#00007f": true, "#7f007f": true, "#007f7f": true, "#e5e5e5": true,
	"#555555": true, "#ff0000": true, "#00ff00": true, "#ffff00": true,
	"#0000ff": true, "#ff00ff": true, "#00ffff": true, "#ffffff": true,
}

// usesPalette reports whether a theme's code highlighting uses only the 16
// palette colours, so it should be rendered with palette codes.
func usesPalette(cfg ansi.StyleConfig) bool {
	if cfg.CodeBlock.Chroma == nil {
		return false
	}
	data, err := json.Marshal(cfg.CodeBlock.Chroma)
	if err != nil {
		return false
	}
	var styles map[string]map[string]any
	if json.Unmarshal(data, &styles) != nil {
		return false
	}
	any := false
	for _, st := range styles {
		for _, k := range []string{"color", "background_color"} {
			if c, ok := st[k].(string); ok && c != "" {
				if !chroma16[c] {
					return false
				}
				any = true
			}
		}
	}
	return any
}
