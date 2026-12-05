package browser

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestProfileInUse(t *testing.T) {
	host, _ := os.Hostname()
	tests := []struct {
		name   string
		target string // SingletonLock symlink target; "" for none
		want   bool
	}{
		{"no lock", "", false},
		{"live process", host + "-" + strconv.Itoa(os.Getpid()), true},
		{"dead process", host + "-999999999", false},
		{"another machine", "elsewhere-" + strconv.Itoa(os.Getpid()), false},
		{"garbage", "nonsense", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if tt.target != "" {
				if err := os.Symlink(tt.target, filepath.Join(dir, "SingletonLock")); err != nil {
					t.Fatal(err)
				}
			}
			if got := profileInUse(dir); got != tt.want {
				t.Errorf("profileInUse = %v, want %v", got, tt.want)
			}
		})
	}
}

// Two apocs at once: the second gets a temporary profile instead of
// failing, and removes it when it closes.
func TestRodSecondInstance(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<title>hi</title><p>hello</p>"))
	}))
	defer srv.Close()

	first := newTestRod(t) // sets XDG_DATA_HOME, so both share one profile
	second, err := NewRod()
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	for i, r := range []*Rod{first, second} {
		page, err := r.NewSession().Navigate(ctx, srv.URL)
		if err != nil {
			t.Fatalf("instance %d: %v", i+1, err)
		}
		if !strings.Contains(page.HTML, "hello") {
			t.Errorf("instance %d: page %q", i+1, page.HTML)
		}
	}
	if first.Name() != "chromium" || second.Name() != "chromium (temp profile)" {
		t.Errorf("names: %q, %q", first.Name(), second.Name())
	}

	second.mu.Lock()
	tmp := second.launcher.Get("user-data-dir")
	second.mu.Unlock()
	if err := second.Close(); err != nil {
		t.Logf("close: %v", err)
	}
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Errorf("temporary profile %s not removed: %v", tmp, err)
	}
}
