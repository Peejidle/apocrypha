package browser

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

// FieldKind classifies a form control by how the user edits it.
type FieldKind int

const (
	KindText     FieldKind = iota // text, email, search, url, tel, number, dates…
	KindPassword                  // text, but masked
	KindTextArea                  // multi-line text
	KindCheckbox                  // on/off
	KindRadio                     // one of a group sharing a name
	KindSelect                    // pick from Options
	KindSubmit                    // a button that submits the form
	KindHidden                    // not shown, but submitted (CSRF tokens etc.)
	KindFile                      // not supported; shown as such
	KindOther                     // reset/button/etc.: neither shown nor submitted
)

// Option is one choice of a <select>.
type Option struct {
	Value, Label string
}

// Field is one control of a Form.
type Field struct {
	// Index is the control's position in the browser's form.elements list
	// (or, for Form.Index == -1, among the page's form-less controls). It is
	// how the rod backend finds the live element again.
	Index    int
	Name     string
	Type     string // the type attribute, lower-cased; tag name for non-inputs
	Kind     FieldKind
	Label    string // human-readable: <label>, aria-label, placeholder or name
	Value    string // current value (for checkboxes/radios, the submitted value)
	Checked  bool
	Options  []Option // KindSelect only
	Disabled bool
}

// Visible reports whether the field should be shown for editing.
func (f Field) Visible() bool {
	switch f.Kind {
	case KindHidden, KindOther:
		return false
	}
	return !f.Disabled
}

// Form is a form on the page.
type Form struct {
	// Index is the form's position in document.forms, or -1 for the
	// pseudo-form of controls that sit outside any <form> (common in
	// script-driven login pages).
	Index   int
	Name    string // id, name or aria-label, for the form picker
	Action  string // absolute URL the form submits to
	Method  string // "GET" or "POST"
	Enctype string
	Fields  []Field
}

// Editable returns the fields shown to the user, in page order.
func (f Form) Editable() []Field {
	var out []Field
	for _, fl := range f.Fields {
		if fl.Visible() {
			out = append(out, fl)
		}
	}
	return out
}

// Submission is what the user filled in. Values holds the text of text-like
// and select fields; Checked holds checkbox and radio states. Both are keyed
// by Field.Index; fields not mentioned keep their current value. Submitter
// is the Index of the submit button used, or -1 for the default.
type Submission struct {
	Form      Form
	Values    map[int]string
	Checked   map[int]bool
	Submitter int
}

// value returns the field's value after the user's edits.
func (s Submission) value(f Field) string {
	if v, ok := s.Values[f.Index]; ok {
		return v
	}
	return f.Value
}

// checked returns the field's checked state after the user's edits.
func (s Submission) checked(f Field) bool {
	if c, ok := s.Checked[f.Index]; ok {
		return c
	}
	return f.Checked
}

// listedTags are the elements that appear in a form's elements collection,
// in the HTML standard's terms "listed elements" (minus <object>, <output>
// and <fieldset>, which carry no value but still count for indexing).
var listedTags = map[string]bool{
	"button": true, "fieldset": true, "input": true, "object": true,
	"output": true, "select": true, "textarea": true,
}

// ParseForms extracts the page's forms from its HTML. Relative actions are
// resolved against pageURL. Controls outside any <form> are collected into a
// final pseudo-form with Index -1, if there are any worth showing.
//
// Controls linked to a form by a form="id" attribute from elsewhere in the
// page are not supported.
func ParseForms(doc, pageURL string) ([]Form, error) {
	root, err := html.Parse(strings.NewReader(doc))
	if err != nil {
		return nil, err
	}
	base, _ := url.Parse(pageURL)
	labels := labelsByID(root)

	var forms []Form
	orphans := Form{Index: -1, Name: "fields outside a form", Action: pageURL, Method: "GET"}
	orphanIdx := 0

	var walk func(n *html.Node, form *Form)
	walk = func(n *html.Node, form *Form) {
		if n.Type == html.ElementNode {
			switch {
			case n.Data == "form" && form == nil:
				f := Form{
					Index:   len(forms),
					Name:    firstNonEmpty(attr(n, "id"), attr(n, "name"), attr(n, "aria-label")),
					Action:  resolve(base, attr(n, "action"), pageURL),
					Method:  strings.ToUpper(attr(n, "method")),
					Enctype: strings.ToLower(attr(n, "enctype")),
				}
				if f.Method != "POST" {
					f.Method = "GET"
				}
				forms = append(forms, f)
				fp := &forms[len(forms)-1]
				for c := n.FirstChild; c != nil; c = c.NextSibling {
					walk(c, fp)
				}
				return

			case listedTags[n.Data] && !(n.Data == "input" && strings.EqualFold(attr(n, "type"), "image")):
				if form != nil {
					form.Fields = append(form.Fields, parseField(n, len(form.Fields), labels))
				} else if n.Data == "input" || n.Data == "select" || n.Data == "textarea" || n.Data == "button" {
					// Mirrors the rod backend's orphan query:
					// querySelectorAll("input,select,textarea,button") without a form.
					orphans.Fields = append(orphans.Fields, parseField(n, orphanIdx, labels))
					orphanIdx++
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, form)
		}
	}
	walk(root, nil)

	if len(orphans.Editable()) > 0 {
		forms = append(forms, orphans)
	}
	return forms, nil
}

// parseField reads one control.
func parseField(n *html.Node, index int, labels map[string]string) Field {
	typ := strings.ToLower(attr(n, "type"))
	f := Field{
		Index:    index,
		Name:     attr(n, "name"),
		Disabled: hasAttr(n, "disabled"),
	}

	switch n.Data {
	case "input":
		if typ == "" {
			typ = "text"
		}
		f.Value = attr(n, "value")
		switch typ {
		case "password":
			f.Kind = KindPassword
		case "checkbox", "radio":
			f.Kind = KindCheckbox
			if typ == "radio" {
				f.Kind = KindRadio
			}
			f.Checked = hasAttr(n, "checked")
			if f.Value == "" {
				f.Value = "on"
			}
		case "submit":
			f.Kind = KindSubmit
		case "hidden":
			f.Kind = KindHidden
		case "file":
			f.Kind = KindFile
		case "reset", "button", "image":
			f.Kind = KindOther
		default:
			f.Kind = KindText
		}
	case "textarea":
		typ = "textarea"
		f.Kind = KindTextArea
		f.Value = textOf(n)
	case "select":
		typ = "select"
		f.Kind = KindSelect
		var walk func(*html.Node)
		walk = func(c *html.Node) {
			if c.Type == html.ElementNode && c.Data == "option" {
				label := strings.Join(strings.Fields(textOf(c)), " ")
				val := label
				if v, ok := attrOK(c, "value"); ok {
					val = v
				}
				f.Options = append(f.Options, Option{Value: val, Label: label})
				if hasAttr(c, "selected") || len(f.Options) == 1 {
					f.Value = val // the first option is selected by default
				}
				return
			}
			for k := c.FirstChild; k != nil; k = k.NextSibling {
				walk(k)
			}
		}
		walk(n)
	case "button":
		if typ == "" {
			typ = "submit" // a <button> in a form submits unless told otherwise
		}
		f.Value = attr(n, "value")
		if typ == "submit" {
			f.Kind = KindSubmit
		} else {
			f.Kind = KindOther
		}
	default: // fieldset, object, output: indexed, never submitted
		typ = n.Data
		f.Kind = KindOther
	}
	f.Type = typ

	// Label: a submit button is named by its text; other controls by the
	// <label> pointing at them, the one around them, or their own hints.
	if f.Kind == KindSubmit {
		f.Label = firstNonEmpty(strings.TrimSpace(textOf(n)), attr(n, "value"), attr(n, "aria-label"), "Submit")
	} else {
		f.Label = firstNonEmpty(
			labels[attr(n, "id")],
			enclosingLabel(n),
			attr(n, "aria-label"),
			attr(n, "placeholder"),
			attr(n, "title"),
			f.Name,
			f.Type,
		)
	}
	return f
}

// Encode returns the submitted name/value pairs, following the HTML form
// submission rules: disabled and nameless controls are skipped, checkboxes
// and radios only count when checked, and only the clicked submit button is
// included.
func (s Submission) Encode() url.Values {
	v := url.Values{}
	submitter := s.submitter()
	for _, f := range s.Form.Fields {
		if f.Name == "" || f.Disabled {
			continue
		}
		switch f.Kind {
		case KindCheckbox, KindRadio:
			if s.checked(f) {
				v.Add(f.Name, f.Value)
			}
		case KindSubmit:
			if submitter != nil && submitter.Index == f.Index {
				v.Add(f.Name, f.Value)
			}
		case KindOther, KindFile:
		default:
			v.Add(f.Name, s.value(f))
		}
	}
	return v
}

// submitter returns the submit button used, or the form's first one when
// the user just pressed Enter (as browsers do), or nil.
func (s Submission) submitter() *Field {
	for i, f := range s.Form.Fields {
		if f.Kind == KindSubmit && !f.Disabled && (s.Submitter < 0 || f.Index == s.Submitter) {
			return &s.Form.Fields[i]
		}
	}
	return nil
}

// Request returns the method, URL, body and content type a browser would
// send for this submission.
func (s Submission) Request() (method, target string, body []byte, contentType string, err error) {
	values := s.Encode()
	action, err := url.Parse(s.Form.Action)
	if err != nil {
		return "", "", nil, "", fmt.Errorf("form action: %w", err)
	}
	if s.Form.Method != "POST" {
		action.RawQuery = values.Encode()
		action.Fragment = ""
		return "GET", action.String(), nil, "", nil
	}
	if s.Form.Enctype == "multipart/form-data" {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		for k, vs := range values {
			for _, val := range vs {
				if err := w.WriteField(k, val); err != nil {
					return "", "", nil, "", err
				}
			}
		}
		if err := w.Close(); err != nil {
			return "", "", nil, "", err
		}
		return "POST", action.String(), buf.Bytes(), w.FormDataContentType(), nil
	}
	return "POST", action.String(), []byte(values.Encode()), "application/x-www-form-urlencoded", nil
}

// labelsByID maps element IDs to the text of <label for="id">.
func labelsByID(root *html.Node) map[string]string {
	out := map[string]string{}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "label" {
			if id := attr(n, "for"); id != "" {
				out[id] = strings.Join(strings.Fields(textOf(n)), " ")
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return out
}

// enclosingLabel returns the text of a <label> wrapping n, minus n's own
// text (a wrapped <select> would otherwise contribute all its options).
func enclosingLabel(n *html.Node) string {
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Type == html.ElementNode && p.Data == "label" {
			full := strings.Join(strings.Fields(textOf(p)), " ")
			own := strings.Join(strings.Fields(textOf(n)), " ")
			return strings.TrimSpace(strings.Replace(full, own, "", 1))
		}
		if p.Type == html.ElementNode && p.Data == "form" {
			return ""
		}
	}
	return ""
}

func resolve(base *url.URL, ref, fallback string) string {
	if strings.TrimSpace(ref) == "" {
		return fallback
	}
	u, err := url.Parse(strings.TrimSpace(ref))
	if err != nil {
		return fallback
	}
	if base != nil {
		u = base.ResolveReference(u)
	}
	return u.String()
}

func textOf(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

func attr(n *html.Node, key string) string {
	v, _ := attrOK(n, key)
	return v
}

func attrOK(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val, true
		}
	}
	return "", false
}

func hasAttr(n *html.Node, key string) bool {
	_, ok := attrOK(n, key)
	return ok
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	return ""
}
