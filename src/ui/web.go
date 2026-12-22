package ui

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/log"
)

// Remote documents (design B3): following an http(s) link loads
// the target into the pager instead of handing it to the OS
// opener. Zogg fetches the page itself — a plain GET, no
// cookies, no auth headers — and an HTML page is converted to
// Markdown by the external command named by the html_converter
// config value, following B14's pattern: the external process
// converts, zogg owns the result. The converted (or fetched)
// Markdown then goes through the ordinary rendering pipeline.
//
// A remote document's identity is the final URL after redirects:
// it is the document's path in history stops and the session
// state, and its note in the status bar. Relative destinations
// inside it resolve against that URL when followed; destinations
// that cannot resolve against it — file: URLs above all — are
// inert, so a converted page is never a route into the reader's
// filesystem.
//
// Loaded Markdown is cached, keyed by the final URL: on disk in
// a wget-style <host>/<path> layout under the web cache
// directory (config web_cache: disk, the default), or in memory
// only (web_cache: memory). Loads are cache-first; reload
// bypasses the cache and refreshes the entry.

const (
	// webFetchTimeout bounds the fetch itself; unlike the
	// converter timeout it is not configurable (v1.10.0).
	webFetchTimeout = 15 * time.Second
	webMaxBodyBytes = 5 << 20 // 5 MiB
)

// isRemoteURL reports whether s is an http(s) URL with a host —
// the identity form of a remote document, and the shape of an
// http(s) link destination worth loading.
func isRemoteURL(s string) bool {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https"
}

// webLoadResult is the outcome of one remote load: exactly one of
// md (loaded), err (failed; no navigation), or external (an HTML
// target with no converter configured — hand the URL to the OS
// opener, as before B3) is set.
type webLoadResult struct {
	md       markdown
	err      error
	external string
}

// webLoadFailedMsg reports a remote load that failed; the pager
// surfaces it as a status message and does not navigate.
type webLoadFailedMsg struct {
	url string
	err error
	// loadID ties the failure to the tracked load (v1.10.0); a
	// cancelled load's failure is dropped silently.
	loadID int
}

// webExternalMsg asks the pager to hand a URL to the OS opener:
// an HTML target followed while html_converter is empty (design
// B3, Q12).
type webExternalMsg struct {
	url    string
	loadID int
}

// loadRemoteDocument loads the document at rawURL, cache-first
// unless bypass is set (reload). It fetches, follows redirects,
// classifies the response, converts HTML through the configured
// converter, and stores the resulting Markdown in the cache
// under the final URL.
func loadRemoteDocument(cfg Config, cache *webCache, rawURL string, bypass bool) webLoadResult {
	return loadRemoteDocumentCtx(context.Background(), cfg, cache, rawURL, bypass)
}

// loadRemoteDocumentCtx is loadRemoteDocument under a context
// the pager can cancel with Esc (v1.10.0): cancelling aborts
// the fetch and the converter alike.
func loadRemoteDocumentCtx(ctx context.Context, cfg Config, cache *webCache, rawURL string, bypass bool) webLoadResult {
	bypass = bypass || cfg.NoCache
	if !bypass && cache.searchFormKnown(cfg, rawURL) {
		if body, ok := cache.get(cfg, rawURL); ok && !nearEmptyCached(body) {
			return webLoadResult{md: markdown{localPath: rawURL, Note: rawURL, Body: body,
				searchForm: cache.getSearchForm(cfg, rawURL)}}
		}
	}
	data, contentType, finalURL, err := fetchWebPage(ctx, cfg, rawURL)
	if err != nil {
		// A pre-B32 cache entry refetched only for
		// search-form detection (v2.9.5) still serves
		// when the network fails.
		if !bypass {
			if body, ok := cache.get(cfg, rawURL); ok {
				return webLoadResult{md: markdown{localPath: rawURL, Note: rawURL, Body: body}}
			}
		}
		return webLoadResult{err: err}
	}
	if finalURL != rawURL && !bypass && cache.searchFormKnown(cfg, finalURL) {
		if body, ok := cache.get(cfg, finalURL); ok && !nearEmptyCached(body) {
			return webLoadResult{md: markdown{localPath: finalURL, Note: finalURL, Body: body,
				searchForm: cache.getSearchForm(cfg, finalURL)}}
		}
	}
	if classifyWebTarget(contentType, finalURL) == webHTML &&
		botChallenge(data) {
		host := finalURL
		if u, err := url.Parse(finalURL); err == nil && u.Host != "" {
			host = strings.TrimPrefix(u.Host, "www.")
		}
		return webLoadResult{err: fmt.Errorf(
			"%s served a bot challenge", host)}
	}
	var body string
	if classifyWebTarget(contentType, finalURL) == webMarkdown {
		body = string(data)
	} else {
		if strings.TrimSpace(cfg.HTMLConverter) == "" {
			return webLoadResult{external: rawURL}
		}
		var converted string
		var err error
		if strings.TrimSpace(cfg.HTMLConverter) == "native" {
			converted, err = convertHTMLNative(finalURL, data)
		} else {
			converted, err = convertHTMLPage(ctx, cfg, finalURL, data)
			if err == nil {
				// External converters may strip
				// fragment-only links and their targets
				// (mdream minimal does; v2.7.6): restore
				// both from the fetched HTML.
				converted = restoreFragmentLinks(converted, data, finalURL)
				converted = fallbackTooLittleConversion(converted, finalURL, data)
			}
		}
		if err != nil {
			return webLoadResult{err: err}
		}
		body = converted
	}
	var form *siteSearchForm
	if classifyWebTarget(contentType, finalURL) == webHTML {
		form = detectSiteSearch(data, finalURL)
	}
	cache.put(cfg, finalURL, body)
	cache.putSearchForm(cfg, finalURL, form)
	return webLoadResult{md: markdown{localPath: finalURL, Note: finalURL, Body: body, Modtime: time.Now(), searchForm: form}}
}

// nearEmptyCached reports a cached conversion that is
// near-empty — frontmatter and at most a title heading
// (v2.9.10: HN cached at 28 bytes, title only, from
// before the v2.9.8 too-little fallback, and served
// as-is forever). Such an entry refetches and
// reconverts instead of serving; on fetch failure the
// cache still serves as the fallback below.
func nearEmptyCached(body string) bool {
	if !strings.HasPrefix(body, "---\n") {
		return false // a plain small document is not stale
	}
	s := body
	if i := strings.Index(s[4:], "\n---"); i >= 0 {
		s = s[4+i+4:]
	}
	// Nothing past the frontmatter but a title heading.
	var rest []string
	for _, ln := range strings.Split(s, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(ln), "#") {
			rest = append(rest, ln)
		}
	}
	return len(strings.Fields(strings.Join(rest, " "))) == 0
}

// fetchWebPage GETs rawURL with the pager's limits and returns
// the body, the response's content type, and the final URL after
// redirects.
func fetchWebPage(ctx context.Context, cfg Config, rawURL string) (data []byte, contentType, finalURL string, err error) {
	ua := cfg.UserAgent
	if ua == "" {
		ua = "zogg"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", "", fmt.Errorf("cannot load %s: %w", rawURL, err)
	}
	req.Header.Set("User-Agent", ua)
	client := &http.Client{Timeout: webFetchTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", "", fmt.Errorf("cannot load %s: %w", rawURL, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", "", fmt.Errorf("cannot load %s: %s", rawURL, resp.Status)
	}
	data, err = io.ReadAll(io.LimitReader(resp.Body, webMaxBodyBytes+1))
	if err != nil {
		return nil, "", "", fmt.Errorf("cannot load %s: %w", rawURL, err)
	}
	if len(data) > webMaxBodyBytes {
		return nil, "", "", fmt.Errorf("cannot load %s: response exceeds the %d MiB limit", rawURL, webMaxBodyBytes>>20)
	}
	final := rawURL
	if resp.Request != nil && resp.Request.URL != nil {
		final = resp.Request.URL.String()
	}
	return data, resp.Header.Get("Content-Type"), final, nil
}

type webTargetKind int

const (
	webMarkdown webTargetKind = iota
	webHTML
)

// classifyWebTarget decides whether a fetched page is Markdown
// (rendered directly) or HTML (converted). The content type
// decides first; an absent or generic type falls back to the
// path extension (design B3, Q9). No content sniffing beyond
// that.
func classifyWebTarget(contentType, finalURL string) webTargetKind {
	if mt, _, err := mime.ParseMediaType(contentType); err == nil {
		switch strings.ToLower(mt) {
		case "text/html", "application/xhtml+xml":
			return webHTML
		case "text/markdown", "text/x-markdown", "text/plain":
			return webMarkdown
		}
	}
	if u, err := url.Parse(finalURL); err == nil {
		switch strings.ToLower(path.Ext(u.Path)) {
		case ".md", ".markdown":
			return webMarkdown
		}
	}
	return webHTML
}

// convertHTMLPage runs the configured converter on one fetched
// page: the converter value is a command line or a script path
// (v1.10.0), the page's final URL is appended as the last
// argument (so `mdream --origin` works unwrapped, and a
// self-fetching tool can ignore stdin), the HTML is on stdin,
// and the converted Markdown is read from stdout — the B14
// invocation shape. Relative destinations the converter leaves
// relative are resolved by zogg at follow time (design B3,
// Q2). The run is bounded by html_converter_timeout and by the
// caller's context, which Esc cancels.
func convertHTMLPage(ctx context.Context, cfg Config, pageURL string, html []byte) (string, error) {
	converter := cfg.HTMLConverter
	argv, err := splitCommandLine(converter)
	if err != nil {
		return "", fmt.Errorf("converter %s: %w", converter, err)
	}
	if len(argv) == 0 {
		return "", fmt.Errorf("converter %s: empty command line", converter)
	}
	timeout := rendererTimeout(cfg.HTMLConverterTimeout)
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	argv = append(argv, pageURL)
	cmd := exec.CommandContext(runCtx, argv[0], argv[1:]...) //nolint:gosec // the converter is the user's own configured command
	// A converter that spawns children (a browser, say) leaves
	// them holding the stdout pipe after the kill; bound the
	// wait for it so the timeout is real.
	cmd.WaitDelay = time.Second
	cmd.Stdin = bytes.NewReader(html)
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if runCtx.Err() == context.DeadlineExceeded {
		return "", fmt.Errorf("converter %s timed out after %s", converter, timeout)
	}
	if err != nil {
		return "", fmt.Errorf("converter %s failed: %w", converter, err)
	}
	md := string(out)
	if strings.TrimSpace(md) == "" {
		return "", fmt.Errorf("converter %s produced no output for %s", converter, pageURL)
	}
	// Logical lines for source view (v2.15.1): no
	// alignment padding, no injected breaks.
	return normalizeConvertedMarkdown(md), nil
}

// webCache holds loaded remote Markdown, keyed by final URL. In
// disk mode (the default) entries live on disk in a wget-style
// layout and are mirrored in memory; in memory mode nothing is
// written to disk.
type webCache struct {
	mu    sync.Mutex
	mem   map[string]string
	forms map[string]*siteSearchForm
}

func newWebCache() *webCache {
	return &webCache{mem: make(map[string]string)}
}

func webCacheMemoryOnly(cfg Config) bool {
	return strings.EqualFold(strings.TrimSpace(cfg.WebCache), "memory")
}

func (c *webCache) get(cfg Config, rawURL string) (string, bool) {
	if cfg.NoCache {
		return "", false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if body, ok := c.mem[rawURL]; ok {
		return body, true
	}
	if webCacheMemoryOnly(cfg) {
		return "", false
	}
	p, err := webCachePath(cfg, rawURL)
	if err != nil {
		return "", false
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return "", false
	}
	body := string(data)
	c.mem[rawURL] = body
	return body, true
}

func (c *webCache) put(cfg Config, rawURL, body string) {
	if cfg.NoCache {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.mem[rawURL] = body
	if webCacheMemoryOnly(cfg) {
		return
	}
	p, err := webCachePath(cfg, rawURL)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil { //nolint:gosec
		log.Debug("web cache: cannot create directory", "err", err)
		return
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil { //nolint:gosec // cached public pages, not secrets
		log.Debug("web cache: cannot write entry", "err", err)
	}
}

// webCacheRoot is the root of the on-disk web cache: the
// configured directory, or zogg/web-cache under the user's cache
// directory.
func webCacheRoot(cfg Config) string {
	if cfg.WebCacheDir != "" {
		return cfg.WebCacheDir
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(base, "zogg", "web-cache")
}

// webCachePath maps a URL to its cache file in a wget-style
// layout: <root>/v3/<host>/<path segments> (the version
// segment orphans entries converted by older converters:
// v2 in v2.7.6 for fragment-link restoration, v3 in
// v2.13.4 for table anchors and borderless tables —
// they would otherwise keep serving pages with footnote
// anchors lost and borderless tables framed), where a
// directory URL
// (path empty or ending in "/") takes an "index" leaf, a query
// string becomes a sanitised "@" suffix on the leaf, and the
// leaf carries a .md extension unless it already ends in one.
// Every segment is sanitised, so no URL can make the result
// escape the cache root.
func webCachePath(cfg Config, rawURL string) (string, error) {
	root := webCacheRoot(cfg)
	if root == "" {
		return "", fmt.Errorf("no web cache directory")
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	parts := []string{"v3", sanitiseCacheSegment(u.Host)}
	for _, seg := range strings.Split(u.Path, "/") {
		if seg == "" {
			continue
		}
		parts = append(parts, sanitiseCacheSegment(seg))
	}
	if len(parts) == 2 || strings.HasSuffix(u.Path, "/") {
		parts = append(parts, "index")
	}
	leaf := parts[len(parts)-1]
	if u.RawQuery != "" {
		sum := sha256.Sum256([]byte(u.RawQuery))
		q := sanitiseCacheSegment(u.RawQuery)
		if len(q) > 48 {
			q = q[:48]
		}
		leaf += "@" + q + "-" + hex.EncodeToString(sum[:4])
	}
	if !strings.HasSuffix(strings.ToLower(leaf), ".md") && !strings.HasSuffix(strings.ToLower(leaf), ".markdown") {
		leaf += ".md"
	}
	parts[len(parts)-1] = leaf
	p := filepath.Join(append([]string{root}, parts...)...)
	if !strings.HasPrefix(p, filepath.Clean(root)+string(os.PathSeparator)) {
		return "", fmt.Errorf("cache path for %s escapes the cache root", rawURL)
	}
	return p, nil
}

// sanitiseCacheSegment reduces one cache path segment (host,
// path segment, or query) to [A-Za-z0-9._-], replacing every
// other byte with "_". A segment that reduces to "", "." or
// ".." becomes "_", so a crafted URL cannot traverse.
func sanitiseCacheSegment(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
			c == '.' || c == '_' || c == '-' {
			b.WriteByte(c)
		} else {
			b.WriteByte('_')
		}
	}
	out := b.String()
	if out == "" || out == "." || out == ".." {
		return "_"
	}
	return out
}

// searchFormKnown reports whether detection has run for
// a URL: a memory entry (nil included) or a sidecar on
// disk, the negative marker included. A cached page
// without one predates B32 — its search form was never
// looked for (gutenberg.org, v2.9.5) — so the loader
// refetches it once instead of serving it formless.
func (c *webCache) searchFormKnown(cfg Config, rawURL string) bool {
	if cfg.NoCache {
		return true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.forms[rawURL]; ok {
		return true
	}
	if webCacheMemoryOnly(cfg) {
		return true // nothing persists; a memory miss fetches anyway
	}
	p, err := webCachePath(cfg, rawURL)
	if err != nil {
		return true
	}
	_, err = os.Stat(p + ".search.json")
	return err == nil
}

// getSearchForm returns the cached detected search form
// for a URL (design B32), from memory or its sidecar.
func (c *webCache) getSearchForm(cfg Config, rawURL string) *siteSearchForm {
	if cfg.NoCache {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if f, ok := c.forms[rawURL]; ok {
		return f
	}
	if webCacheMemoryOnly(cfg) {
		return nil
	}
	p, err := webCachePath(cfg, rawURL)
	if err != nil {
		return nil
	}
	data, err := os.ReadFile(p + ".search.json")
	if err != nil {
		return nil
	}
	var f siteSearchForm
	if json.Unmarshal(data, &f) != nil || f.Action == "" || f.None {
		return nil
	}
	if c.forms == nil {
		c.forms = map[string]*siteSearchForm{}
	}
	c.forms[rawURL] = &f
	return &f
}

func (c *webCache) putSearchForm(cfg Config, rawURL string, f *siteSearchForm) {
	if cfg.NoCache {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.forms == nil {
		c.forms = map[string]*siteSearchForm{}
	}
	c.forms[rawURL] = f
	if webCacheMemoryOnly(cfg) {
		return
	}
	p, err := webCachePath(cfg, rawURL)
	if err != nil {
		return
	}
	if f == nil {
		// Negative marker (v2.9.5): detection ran, no
		// form — distinct from a pre-B32 cache entry
		// with no sidecar at all.
		f = &siteSearchForm{None: true}
	}
	if data, err := json.Marshal(f); err == nil {
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p+".search.json", data, 0o644)
	}
}
