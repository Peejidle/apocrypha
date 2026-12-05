package ui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/Peejidle/apocrypha/internal/browser"
)

// Forms (i).
//
// Pressing i parses the forms out of the current page. With several, a
// picker comes first. The chosen form opens in an editor that takes the
// page area: one row per visible control, with Bubble Tea text inputs for
// text fields. Submitting hands the values to the tab's backend session,
// which fills the real page (rod) or builds the request (lite), and the
// resulting page loads like any navigation.

// formRow is one editable row of the form editor.
type formRow struct {
	field   browser.Field
	input   textinput.Model // text-like fields
	checked bool            // checkboxes and radios
	opt     int             // selected option, for selects
}

// formEditor is the state of the open form (and the picker before it).
type formEditor struct {
	forms  []browser.Form // the page's fillable forms, for the picker
	pick   int            // picker cursor
	form   browser.Form   // the form being edited
	rows   []formRow
	cursor int
}

// openForms starts filling in a form on the current page.
func (m *Model) openForms() tea.Cmd {
	if m.tab.page == nil {
		m.setInfo("no page loaded")
		return nil
	}
	all, err := browser.ParseForms(m.tab.page.HTML, m.tab.page.URL)
	if err != nil {
		m.setError(fmt.Errorf("reading forms: %w", err))
		return nil
	}
	var forms []browser.Form
	for _, f := range all {
		if len(f.Editable()) > 0 {
			forms = append(forms, f)
		}
	}
	switch len(forms) {
	case 0:
		m.setInfo("no forms on this page")
		return nil
	case 1:
		m.formEd = formEditor{forms: forms}
		return m.editForm(forms[0])
	}
	m.formEd = formEditor{forms: forms}
	m.input = modeFormPick
	return nil
}

// editForm opens the editor on f.
func (m *Model) editForm(f browser.Form) tea.Cmd {
	m.formEd.form = f
	m.formEd.rows = nil
	m.formEd.cursor = 0
	for _, fl := range f.Editable() {
		r := formRow{field: fl, checked: fl.Checked}
		switch fl.Kind {
		case browser.KindText, browser.KindPassword, browser.KindTextArea:
			ti := textinput.New()
			ti.Prompt = ""
			ti.CharLimit = 4096
			ti.Width = max(m.width-labelWidth-10, 10)
			ti.SetValue(fl.Value)
			if fl.Kind == browser.KindPassword {
				ti.EchoMode = textinput.EchoPassword
				ti.EchoCharacter = '•'
			}
			ti.Cursor.SetMode(m.cursorMode)
			r.input = ti
		case browser.KindSelect:
			for i, o := range fl.Options {
				if o.Value == fl.Value {
					r.opt = i
				}
			}
		}
		m.formEd.rows = append(m.formEd.rows, r)
	}
	m.input = modeForm
	return m.focusRow(0)
}

// focusRow moves the cursor to row i, focusing its text input if it has
// one. File rows can't be edited and are skipped over.
func (m *Model) focusRow(i int) tea.Cmd {
	rows := m.formEd.rows
	if len(rows) == 0 {
		return nil
	}
	dir := 1
	if i < m.formEd.cursor {
		dir = -1
	}
	i = ((i % len(rows)) + len(rows)) % len(rows)
	for range rows {
		if rows[i].field.Kind != browser.KindFile {
			break
		}
		i = ((i+dir)%len(rows) + len(rows)) % len(rows)
	}
	for j := range rows {
		rows[j].input.Blur()
	}
	m.formEd.cursor = i
	if isTextRow(rows[i]) {
		return rows[i].input.Focus()
	}
	return nil
}

func isTextRow(r formRow) bool {
	switch r.field.Kind {
	case browser.KindText, browser.KindPassword, browser.KindTextArea:
		return true
	}
	return false
}

// handleFormPickKey drives the form picker.
func (m Model) handleFormPickKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	ed := &m.formEd
	switch s := msg.String(); {
	case s == "esc" || s == "q":
		m.input = modeNormal
	case s == "j" || s == "down" || s == "tab":
		ed.pick = min(ed.pick+1, len(ed.forms)-1)
	case s == "k" || s == "up" || s == "shift+tab":
		ed.pick = max(ed.pick-1, 0)
	case s == "enter":
		return m, m.editForm(ed.forms[ed.pick])
	case len(s) == 1 && s[0] >= '1' && s[0] <= '9':
		if i := int(s[0] - '1'); i < len(ed.forms) {
			return m, m.editForm(ed.forms[i])
		}
	case s == "ctrl+c":
		m.shutdown()
		return m, tea.Quit
	}
	return m, nil
}

// handleFormKey drives the form editor.
func (m Model) handleFormKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	ed := &m.formEd
	row := &ed.rows[ed.cursor]

	switch msg.String() {
	case "esc":
		m.input = modeNormal
		m.setInfo("form not submitted")
		return m, nil
	case "ctrl+c":
		m.shutdown()
		return m, tea.Quit
	case "tab", "down":
		return m, m.focusRow(ed.cursor + 1)
	case "shift+tab", "up":
		return m, m.focusRow(ed.cursor - 1)
	case "enter":
		submitter := -1
		if row.field.Kind == browser.KindSubmit {
			submitter = row.field.Index
		}
		return m, m.submitForm(submitter)
	}

	switch row.field.Kind {
	case browser.KindCheckbox:
		if msg.String() == " " || msg.String() == "x" {
			row.checked = !row.checked
		}
		return m, nil
	case browser.KindRadio:
		if msg.String() == " " || msg.String() == "x" {
			for i := range ed.rows {
				r := &ed.rows[i]
				if r.field.Kind == browser.KindRadio && r.field.Name == row.field.Name {
					r.checked = false
				}
			}
			row.checked = true
		}
		return m, nil
	case browser.KindSelect:
		n := len(row.field.Options)
		switch msg.String() {
		case "right", "l", " ":
			row.opt = (row.opt + 1) % max(n, 1)
		case "left", "h":
			row.opt = (row.opt - 1 + n) % max(n, 1)
		}
		return m, nil
	case browser.KindSubmit:
		if msg.String() == " " {
			return m, m.submitForm(row.field.Index)
		}
		return m, nil
	}

	if isTextRow(*row) {
		var c tea.Cmd
		row.input, c = row.input.Update(msg)
		return m, c
	}
	return m, nil
}

// submission collects what the user changed.
func (m Model) submission(submitter int) browser.Submission {
	sub := browser.Submission{
		Form:      m.formEd.form,
		Values:    map[int]string{},
		Checked:   map[int]bool{},
		Submitter: submitter,
	}
	for _, r := range m.formEd.rows {
		f := r.field
		switch f.Kind {
		case browser.KindText, browser.KindPassword, browser.KindTextArea:
			if v := r.input.Value(); v != f.Value {
				sub.Values[f.Index] = v
			}
		case browser.KindSelect:
			if r.opt < len(f.Options) && f.Options[r.opt].Value != f.Value {
				sub.Values[f.Index] = f.Options[r.opt].Value
			}
		case browser.KindCheckbox, browser.KindRadio:
			if r.checked != f.Checked {
				sub.Checked[f.Index] = r.checked
			}
		}
	}
	return sub
}

// submitForm closes the editor and submits through the tab's session.
func (m *Model) submitForm(submitter int) tea.Cmd {
	sub := m.submission(submitter)
	m.input = modeNormal
	t := m.tab
	sess := t.sess
	return m.load(t, sub.Form.Action, navPush, func(ctx context.Context) (*browser.Page, error) {
		return sess.Submit(ctx, sub)
	})
}

// labelWidth is the width of the label column in the editor.
const labelWidth = 22

var (
	formTitle   = lipgloss.NewStyle().Bold(true)
	formCursor  = lipgloss.NewStyle().Foreground(lipgloss.Color("5")).Bold(true)
	formLabel   = lipgloss.NewStyle().Foreground(lipgloss.Color("7"))
	formField   = lipgloss.NewStyle().Background(lipgloss.Color("0"))
	formButton  = lipgloss.NewStyle().Background(lipgloss.Color("4")).Foreground(lipgloss.Color("0")).Padding(0, 1)
	formButtonF = lipgloss.NewStyle().Background(lipgloss.Color("5")).Foreground(lipgloss.Color("0")).Bold(true).Padding(0, 1)
)

// formPickView lists the page's forms.
func (m Model) formPickView() string {
	lines := []string{"", "  Forms on this page   j/k move · enter choose · 1-9 pick · esc cancel", ""}
	for i, f := range m.formEd.forms {
		var labels []string
		for _, fl := range f.Editable() {
			if fl.Kind != browser.KindSubmit {
				labels = append(labels, fl.Label)
			}
		}
		name := f.Name
		if name == "" {
			name = "form"
		}
		row := fmt.Sprintf("  %d  %s: %s", i+1, name, strings.Join(labels, ", "))
		row = ansi.Truncate(row, m.width-2, "…")
		if i == m.formEd.pick {
			row = listCursor.Render(row + strings.Repeat(" ", max(m.width-ansi.StringWidth(row), 0)))
		}
		lines = append(lines, row, listURL.Render(ansi.Truncate(fmt.Sprintf("     %s %s", f.Method, f.Action), m.width, "…")))
	}
	return fitHeight(lines, m.vp.Height, 3+2*m.formEd.pick)
}

// formView draws the editor.
func (m Model) formView() string {
	ed := m.formEd
	head := fmt.Sprintf("  %s  %s", formTitle.Render(firstNonEmpty(ed.form.Name, "Form")),
		listURL.Render(ed.form.Method+" "+ed.form.Action))
	lines := []string{"", ansi.Truncate(head, m.width, "…"), ""}
	cursorLine := 0

	for i, r := range ed.rows {
		mark := "  "
		if i == ed.cursor {
			mark = formCursor.Render("▸ ")
			cursorLine = len(lines)
		}
		label := ansi.Truncate(r.field.Label, labelWidth-1, "…")
		label = formLabel.Render(label + strings.Repeat(" ", labelWidth-ansi.StringWidth(label)))

		var control string
		switch r.field.Kind {
		case browser.KindText, browser.KindPassword, browser.KindTextArea:
			control = formField.Render(r.input.View())
		case browser.KindCheckbox:
			control = "[ ]"
			if r.checked {
				control = "[x]"
			}
		case browser.KindRadio:
			control = "( )"
			if r.checked {
				control = "(•)"
			}
		case browser.KindSelect:
			opt := ""
			if r.opt < len(r.field.Options) {
				opt = r.field.Options[r.opt].Label
			}
			control = fmt.Sprintf("‹ %s ›", opt)
		case browser.KindSubmit:
			label = strings.Repeat(" ", labelWidth)
			if i == ed.cursor {
				control = formButtonF.Render(r.field.Label)
			} else {
				control = formButton.Render(r.field.Label)
			}
		case browser.KindFile:
			control = dimText.Render("(file upload not supported)")
		}
		lines = append(lines, ansi.Truncate("  "+mark+label+control, m.width, "…"))
	}

	help := "tab/↓ next · shift-tab/↑ prev · enter submit · esc cancel"
	if len(ed.rows) > 0 {
		switch ed.rows[ed.cursor].field.Kind {
		case browser.KindCheckbox, browser.KindRadio:
			help = "space toggle · " + help
		case browser.KindSelect:
			help = "←/→ choose · " + help
		case browser.KindSubmit:
			help = "enter: submit with this button · esc cancel"
		}
	}
	lines = append(lines, "", dimText.Render("  "+help))
	return fitHeight(lines, m.vp.Height, cursorLine)
}

// fitHeight pads or clips lines to exactly h rows, keeping line focus
// visible.
func fitHeight(lines []string, h, focus int) string {
	if len(lines) > h {
		start := min(max(0, focus-h/2), len(lines)-h)
		lines = lines[start : start+h]
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}
