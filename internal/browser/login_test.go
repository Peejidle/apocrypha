package browser

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// loginServer is a tiny site with three ways to log in:
//
//	/login      a classic POST form with a CSRF token and redirect
//	/spa        form-less fields; script logs in on Enter, then navigates
//	/inline     a form whose submit handler updates the page in place
//
// /home greets the logged-in user, which proves the session cookie stuck.
func loginServer(t *testing.T) *httptest.Server {
	t.Helper()
	const user, pass, csrf = "alice", "pa ss&word", "tok-42"
	loggedIn := func(r *http.Request) bool {
		c, err := r.Cookie("session")
		return err == nil && c.Value == "ok"
	}
	setSession := func(w http.ResponseWriter) {
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "ok", Path: "/"})
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /login", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `<html><head><title>Log in</title></head><body>
			<form action="/login" method="post">
				<input type="hidden" name="csrf" value="%s">
				<label for="u">User</label><input id="u" name="user">
				<label for="p">Password</label><input id="p" name="pass" type="password">
				<button>Log in</button>
			</form></body></html>`, csrf)
	})
	mux.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("csrf") != csrf || r.FormValue("user") != user || r.FormValue("pass") != pass {
			http.Error(w, "bad login: "+r.Form.Encode(), http.StatusForbidden)
			return
		}
		setSession(w)
		http.Redirect(w, r, "/home", http.StatusSeeOther)
	})
	mux.HandleFunc("GET /spa", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><head><title>SPA</title></head><body>
			<input id="u" placeholder="User"><input id="p" type="password" placeholder="Password">
			<script>
			document.getElementById("p").addEventListener("keydown", async (e) => {
				if (e.key !== "Enter") return;
				const body = new URLSearchParams({user: u.value, pass: p.value});
				const r = await fetch("/api/login", {method: "POST", body});
				if (r.ok) location.href = "/home";
			});
			</script></body></html>`)
	})
	mux.HandleFunc("POST /api/login", func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("user") != user || r.FormValue("pass") != pass {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		setSession(w)
	})
	mux.HandleFunc("GET /inline", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><head><title>Inline</title></head><body>
			<form id="f"><input name="name" aria-label="Name"><button>Greet</button></form>
			<p id="out"></p>
			<script>
			f.addEventListener("submit", (e) => {
				e.preventDefault();
				out.textContent = "Greetings, " + f.elements.name.value + "!";
			});
			</script></body></html>`)
	})
	mux.HandleFunc("GET /home", func(w http.ResponseWriter, r *http.Request) {
		if !loggedIn(r) {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		fmt.Fprint(w, `<html><head><title>Home</title></head><body><p>Welcome back, alice.</p></body></html>`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// fillByLabel builds a submission for form by matching field labels.
func fillByLabel(form Form, vals map[string]string) Submission {
	sub := Submission{Form: form, Values: map[int]string{}, Submitter: -1}
	for _, f := range form.Fields {
		if v, ok := vals[f.Label]; ok {
			sub.Values[f.Index] = v
		}
	}
	return sub
}

// loginFlow runs the classic login on any session.
func loginFlow(t *testing.T, s Session, base string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	page, err := s.Navigate(ctx, base+"/login")
	if err != nil {
		t.Fatal(err)
	}
	forms, err := ParseForms(page.HTML, page.URL)
	if err != nil || len(forms) != 1 {
		t.Fatalf("forms = %v, err = %v", forms, err)
	}
	page, err = s.Submit(ctx, fillByLabel(forms[0], map[string]string{"User": "alice", "Password": "pa ss&word"}))
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if !strings.HasSuffix(page.URL, "/home") || !strings.Contains(page.HTML, "Welcome back, alice") {
		t.Fatalf("after login: %s\n%s", page.URL, page.HTML)
	}
	// The session cookie must persist for later navigations.
	page, err = s.Navigate(ctx, base+"/home")
	if err != nil || !strings.Contains(page.HTML, "Welcome back") {
		t.Fatalf("cookie did not stick: %v %s", err, page.URL)
	}
}

func TestLiteLogin(t *testing.T) {
	srv := loginServer(t)
	loginFlow(t, NewLite().NewSession(), srv.URL)
}

// newTestRod starts a Chromium backend with a throwaway profile, or skips.
func newTestRod(t *testing.T) *Rod {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping Chromium test in -short mode")
	}
	if _, err := exec.LookPath("chromium"); err != nil {
		t.Skip("chromium not installed")
	}
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	r, err := NewRod()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	return r
}

func TestRodLogin(t *testing.T) {
	srv := loginServer(t)
	r := newTestRod(t)

	t.Run("classic form", func(t *testing.T) {
		loginFlow(t, r.NewSession(), srv.URL)
	})

	t.Run("form-less fields submitted with Enter", func(t *testing.T) {
		r := newTestRod(t) // fresh profile: not logged in yet
		s := r.NewSession()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		page, err := s.Navigate(ctx, srv.URL+"/spa")
		if err != nil {
			t.Fatal(err)
		}
		forms, _ := ParseForms(page.HTML, page.URL)
		if len(forms) != 1 || forms[0].Index != -1 {
			t.Fatalf("want one pseudo-form, got %+v", forms)
		}
		page, err = s.Submit(ctx, fillByLabel(forms[0], map[string]string{"User": "alice", "Password": "pa ss&word"}))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(page.HTML, "Welcome back, alice") {
			t.Fatalf("after Enter: %s\n%s", page.URL, page.HTML)
		}
	})

	t.Run("submit handled in page without navigation", func(t *testing.T) {
		s := r.NewSession()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		page, err := s.Navigate(ctx, srv.URL+"/inline")
		if err != nil {
			t.Fatal(err)
		}
		forms, _ := ParseForms(page.HTML, page.URL)
		page, err = s.Submit(ctx, fillByLabel(forms[0], map[string]string{"Name": "Morag"}))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(page.HTML, "Greetings, Morag!") {
			t.Fatalf("in-page update not captured:\n%s", page.HTML)
		}
	})
}
