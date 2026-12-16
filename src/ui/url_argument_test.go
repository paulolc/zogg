package ui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Tests for the URL command-line argument (design B3, v1.9.0):
// an http(s) URL as the argument opens the pager on that URL,
// loaded exactly as a clicked external link is, and becomes
// the first history stop under its final URL.

func TestURLArgumentOpensRemoteDocument(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/old", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/new", http.StatusFound)
	})
	mux.HandleFunc("/new", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/markdown")
		fmt.Fprint(w, "# From URL Arg\n\nbody\n")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	cfg := webCfg()
	cfg.Path = srv.URL + "/old"
	tm := newModel(cfg, "")
	mm, ok := tm.(model)
	if !ok {
		t.Fatalf("newModel returned %T, want the ui model", tm)
	}
	if mm.state != stateShowDocument {
		t.Fatalf("state = %v, want the document view", mm.state)
	}
	if mm.pager.pendingRemoteResume != srv.URL+"/old" {
		t.Fatalf("pendingRemoteResume = %q, want the argument URL", mm.pager.pendingRemoteResume)
	}

	// Drive the load as the model's Init does, then the render,
	// as the pager's message flow does.
	p := mm.pager
	p.setSize(80, 24)
	msg := runCmd(t, p.openRemoteCmd(srv.URL+"/old", false))
	open, isOpen := msg.(openDocMsg)
	if !isOpen {
		t.Fatalf("the URL argument load produced %T, want openDocMsg", msg)
	}
	if open.md.localPath != srv.URL+"/new" {
		t.Fatalf("loaded identity = %q, want the final URL %q", open.md.localPath, srv.URL+"/new")
	}
	p, cmd := p.update(open)
	if cmd == nil {
		t.Fatal("openDocMsg produced no render command")
	}
	rendered, isRendered := runCmd(t, cmd).(contentRenderedMsg)
	if !isRendered {
		t.Fatalf("the render produced %T, want contentRenderedMsg", rendered)
	}
	p, _ = p.update(rendered)

	if len(p.hist) != 1 || p.histIdx != 0 {
		t.Fatalf("history = %d stops at %d, want the URL as the first stop", len(p.hist), p.histIdx)
	}
	if p.hist[0].path != srv.URL+"/new" {
		t.Errorf("first stop = %q, want the final URL %q", p.hist[0].path, srv.URL+"/new")
	}
	if p.remoteBase != srv.URL+"/new" {
		t.Errorf("remoteBase = %q, want the final URL", p.remoteBase)
	}
	if p.renderedPath != srv.URL+"/new" {
		t.Errorf("renderedPath = %q, want the final URL", p.renderedPath)
	}
}
