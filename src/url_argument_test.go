package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
)

// Tests for the URL command-line argument (design B3, v1.9.0).

func TestIsHTTPURL(t *testing.T) {
	cases := []struct {
		arg  string
		want bool
	}{
		{"https://example.com/page", true},
		{"http://127.0.0.1:8080/doc", true},
		{"https://example.com", true},
		{"ftp://example.com/file", false},
		{"github://charmbracelet/glow", false},
		{"example.com/page", false},
		{"/tmp/file.md", false},
		{"file.md", false},
		{"https://", false},
		{"https:///path-only", false},
		{"", false},
	}
	for _, c := range cases {
		if got := isHTTPURL(c.arg); got != c.want {
			t.Errorf("isHTTPURL(%q) = %v, want %v", c.arg, got, c.want)
		}
	}
}

// A URL argument in an invocation that would print — here,
// standard output is not a terminal — fails without fetching
// anything: the print path's exclusion of URL input stands.
func TestURLArgumentNonTTYErrorsWithoutFetching(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "text/markdown")
		fmt.Fprint(w, "# Page\n")
	}))
	defer srv.Close()

	// Standard input as a character device (not a pipe), so the
	// invocation reaches argument routing.
	devnull, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer devnull.Close()
	oldStdin := os.Stdin
	os.Stdin = devnull
	defer func() { os.Stdin = oldStdin }()

	if err := execute(rootCmd, []string{srv.URL}); err == nil {
		t.Fatal("a URL argument without a terminal produced no error")
	}
	if got := hits.Load(); got != 0 {
		t.Errorf("server hits = %d, want 0 (nothing is fetched for print)", got)
	}
}
